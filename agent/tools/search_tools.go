// Copyright 2025 The InfiniFlow Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tools

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"ragflow/common"
	"strings"
	"time"
)

// ================== Common HTTP Client ==================

var httpClient = &http.Client{Timeout: 30 * time.Second}

func doHTTPGet(url string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

func doHTTPPost(url string, body string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequest("POST", url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

// ================== DuckDuckGo ==================

type DuckDuckGoParam struct {
	*ToolParamBase
	TopN    int    `json:"top_n"`
	Channel string `json:"channel"`
}

func NewDuckDuckGoParam() *DuckDuckGoParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "duckduckgo_search",
		Description: "DuckDuckGo is a search engine focused on privacy. It offers search capabilities for web pages, images, and provides translation services.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with DuckDuckGo.",
				Required:    true,
			},
			"channel": {
				Type:        "string",
				Description: "The category of the search: general or news.",
				Enum:        []string{"general", "news"},
				Default:     "general",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &DuckDuckGoParam{ToolParamBase: base, TopN: 10, Channel: "general"}
}

type DuckDuckGo struct {
	*ToolBase
	param *DuckDuckGoParam
}

func NewDuckDuckGo(canvas ToolCanvasInterface, id string, param *DuckDuckGoParam) *DuckDuckGo {
	return &DuckDuckGo{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *DuckDuckGo) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("DuckDuckGo processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	// Use DuckDuckGo HTML API (no official API, use instant answers)
	searchURL := fmt.Sprintf("https://api.duckduckgo.com/?q=%s&format=json&no_html=1&skip_disambig=1",
		url.QueryEscape(query))

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	// Extract related topics
	results := []interface{}{}
	if topics, ok := result["RelatedTopics"].([]interface{}); ok {
		for i, topic := range topics {
			if i >= t.param.TopN {
				break
			}
			if m, ok := topic.(map[string]interface{}); ok {
				results = append(results, m)
			}
		}
	}

	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["Text"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["FirstURL"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["Text"])
			}
			return ""
		},
		nil,
	)

	t.SetOutput("json", results)
	return t.OutputAll(), nil
}

func (t *DuckDuckGo) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nLooking for the most relevant articles.", t.Param.Inputs["query"])
}

// ================== Wikipedia ==================

type WikipediaParam struct {
	*ToolParamBase
	TopN     int    `json:"top_n"`
	Language string `json:"language"`
}

func NewWikipediaParam() *WikipediaParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "wikipedia_search",
		Description: "Wikipedia is the world's largest reference website with information on a wide range of topics.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keyword to execute with wikipedia.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &WikipediaParam{ToolParamBase: base, TopN: 10, Language: "en"}
}

type Wikipedia struct {
	*ToolBase
	param *WikipediaParam
}

func NewWikipedia(canvas ToolCanvasInterface, id string, param *WikipediaParam) *Wikipedia {
	return &Wikipedia{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Wikipedia) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Wikipedia processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	// Use Wikipedia API
	searchURL := fmt.Sprintf("https://%s.wikipedia.org/w/api.php?action=query&list=search&srsearch=%s&format=json&srlimit=%d",
		t.param.Language, url.QueryEscape(query), t.param.TopN)

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results := []interface{}{}
	if queryResult, ok := result["query"].(map[string]interface{}); ok {
		if search, ok := queryResult["search"].([]interface{}); ok {
			results = search
		}
	}

	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("https://%s.wikipedia.org/wiki/%s", t.param.Language, url.PathEscape(fmt.Sprintf("%v", m["title"])))
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["snippet"])
			}
			return ""
		},
		nil,
	)

	return t.OutputAll(), nil
}

func (t *Wikipedia) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nLooking for the most relevant articles.", t.Param.Inputs["query"])
}

// ================== Google (SerpAPI) ==================

type GoogleParam struct {
	*ToolParamBase
	APIKey   string `json:"api_key"`
	Country  string `json:"country"`
	Language string `json:"language"`
	Num      int    `json:"num"`
}

func NewGoogleParam() *GoogleParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "google_search",
		Description: "Search the world's information using Google via SerpAPI.",
		Parameters: map[string]ToolParameter{
			"q": {
				Type:        "string",
				Description: "The search keywords to execute with Google.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &GoogleParam{ToolParamBase: base, Country: "cn", Language: "en", Num: 6}
}

type Google struct {
	*ToolBase
	param *GoogleParam
}

func NewGoogle(canvas ToolCanvasInterface, id string, param *GoogleParam) *Google {
	return &Google{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Google) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Google processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["q"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	if t.param.APIKey == "" {
		t.SetOutput("_ERROR", "SerpAPI API key is required")
		return t.OutputAll(), fmt.Errorf("SerpAPI API key is required")
	}

	// Use SerpAPI
	searchURL := fmt.Sprintf("https://serpapi.com/search.json?engine=google&q=%s&api_key=%s&gl=%s&hl=%s&num=%d",
		url.QueryEscape(query), t.param.APIKey, t.param.Country, t.param.Language, t.param.Num)

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results, _ := result["organic_results"].([]interface{})
	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["link"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["snippet"])
			}
			return ""
		},
		nil,
	)

	t.SetOutput("json", results)
	return t.OutputAll(), nil
}

func (t *Google) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nLooking for the most relevant articles.", t.Param.Inputs["q"])
}

// ================== Tavily ==================

type TavilyParam struct {
	*ToolParamBase
	APIKey      string `json:"api_key"`
	SearchDepth string `json:"search_depth"`
	MaxResults  int    `json:"max_results"`
	Topic       string `json:"topic"`
}

func NewTavilyParam() *TavilyParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "tavily_search",
		Description: "Tavily is a search engine optimized for LLMs, aimed at efficient, quick and persistent search results.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with Tavily.",
				Required:    true,
			},
			"topic": {
				Type:        "string",
				Description: "The category of the search: general or news.",
				Enum:        []string{"general", "news"},
				Default:     "general",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &TavilyParam{ToolParamBase: base, SearchDepth: "basic", MaxResults: 6, Topic: "general"}
}

type Tavily struct {
	*ToolBase
	param *TavilyParam
}

func NewTavily(canvas ToolCanvasInterface, id string, param *TavilyParam) *Tavily {
	return &Tavily{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Tavily) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Tavily processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	if t.param.APIKey == "" {
		t.SetOutput("_ERROR", "Tavily API key is required")
		return t.OutputAll(), fmt.Errorf("Tavily API key is required")
	}

	topic := t.param.Topic
	if v, ok := kwargs["topic"].(string); ok && v != "" {
		topic = v
	}

	// Tavily API
	reqBody, _ := json.Marshal(map[string]interface{}{
		"api_key":      t.param.APIKey,
		"query":        query,
		"search_depth": t.param.SearchDepth,
		"max_results":  t.param.MaxResults,
		"topic":        topic,
	})

	body, err := doHTTPPost("https://api.tavily.com/search", string(reqBody), map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results, _ := result["results"].([]interface{})
	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["url"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				if raw, ok := m["raw_content"].(string); ok && raw != "" {
					return raw
				}
				return fmt.Sprintf("%v", m["content"])
			}
			return ""
		},
		func(r interface{}) float64 {
			if m, ok := r.(map[string]interface{}); ok {
				if score, ok := m["score"].(float64); ok {
					return score
				}
			}
			return 1.0
		},
	)

	t.SetOutput("json", results)
	return t.OutputAll(), nil
}

func (t *Tavily) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nLooking for the most relevant articles.", t.Param.Inputs["query"])
}

// ================== SearXNG ==================

type SearXNGParam struct {
	*ToolParamBase
	TopN       int    `json:"top_n"`
	SearXNGURL string `json:"searxng_url"`
}

func NewSearXNGParam() *SearXNGParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "searxng_search",
		Description: "SearXNG is a privacy-focused metasearch engine that aggregates results from multiple search engines.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with SearXNG.",
				Required:    true,
			},
			"searxng_url": {
				Type:        "string",
				Description: "The base URL of your SearXNG instance.",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &SearXNGParam{ToolParamBase: base, TopN: 10}
}

type SearXNG struct {
	*ToolBase
	param *SearXNGParam
}

func NewSearXNG(canvas ToolCanvasInterface, id string, param *SearXNGParam) *SearXNG {
	return &SearXNG{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *SearXNG) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("SearXNG processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	searxngURL := t.param.SearXNGURL
	if v, ok := kwargs["searxng_url"].(string); ok && v != "" {
		searxngURL = v
	}
	if searxngURL == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	searchURL := fmt.Sprintf("%s/search?q=%s&format=json&categories=general&language=auto&safesearch=1&pageno=1",
		strings.TrimRight(searxngURL, "/"), url.QueryEscape(query))

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results, _ := result["results"].([]interface{})
	if len(results) > t.param.TopN {
		results = results[:t.param.TopN]
	}

	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["url"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["content"])
			}
			return ""
		},
		nil,
	)

	t.SetOutput("json", results)
	return t.OutputAll(), nil
}

func (t *SearXNG) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nSearching with SearXNG for relevant results...", t.Param.Inputs["query"])
}

// ================== ArXiv ==================

type ArXivParam struct {
	*ToolParamBase
	TopN   int    `json:"top_n"`
	SortBy string `json:"sort_by"`
}

func NewArXivParam() *ArXivParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "arxiv_search",
		Description: "arXiv is a free distribution service and an open-access archive for scholarly articles in physics, mathematics, computer science, and more.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with arXiv.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &ArXivParam{ToolParamBase: base, TopN: 12, SortBy: "submittedDate"}
}

type ArXiv struct {
	*ToolBase
	param *ArXivParam
}

func NewArXiv(canvas ToolCanvasInterface, id string, param *ArXivParam) *ArXiv {
	return &ArXiv{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

// ArXivEntry represents an arXiv API entry
type ArXivEntry struct {
	Title   string `xml:"title"`
	Summary string `xml:"summary"`
	ID      string `xml:"id"`
	Link    []struct {
		Href string `xml:"href,attr"`
		Type string `xml:"type,attr"`
	} `xml:"link"`
}

type ArXivFeed struct {
	Entries []ArXivEntry `xml:"entry"`
}

func (t *ArXiv) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("ArXiv processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	sortBy := "submittedDate"
	if t.param.SortBy == "relevance" {
		sortBy = "relevance"
	} else if t.param.SortBy == "lastUpdatedDate" {
		sortBy = "lastUpdatedDate"
	}

	searchURL := fmt.Sprintf("http://export.arxiv.org/api/query?search_query=all:%s&start=0&max_results=%d&sortBy=%s&sortOrder=descending",
		url.QueryEscape(query), t.param.TopN, sortBy)

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var feed ArXivFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		common.Errorf("ArXiv XML parse error: %v", err)
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results := make([]interface{}, len(feed.Entries))
	for i, entry := range feed.Entries {
		pdfURL := entry.ID
		for _, link := range entry.Link {
			if link.Type == "application/pdf" {
				pdfURL = link.Href
				break
			}
		}
		results[i] = map[string]interface{}{
			"title":   strings.TrimSpace(entry.Title),
			"summary": strings.TrimSpace(entry.Summary),
			"url":     pdfURL,
		}
	}

	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["url"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["summary"])
			}
			return ""
		},
		nil,
	)

	return t.OutputAll(), nil
}

func (t *ArXiv) Thoughts() string {
	return fmt.Sprintf("Keywords: %v\nLooking for the most relevant articles.", t.Param.Inputs["query"])
}

// ================== PubMed ==================

type PubMedParam struct {
	*ToolParamBase
	TopN  int    `json:"top_n"`
	Email string `json:"email"`
}

func NewPubMedParam() *PubMedParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "pubmed_search",
		Description: "PubMed is a free database with references and abstracts on life sciences and biomedical topics.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with PubMed.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &PubMedParam{ToolParamBase: base, TopN: 12, Email: "user@example.com"}
}

type PubMed struct {
	*ToolBase
	param *PubMedParam
}

func NewPubMed(canvas ToolCanvasInterface, id string, param *PubMedParam) *PubMed {
	return &PubMed{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *PubMed) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("PubMed processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	// Step 1: Search for IDs
	searchURL := fmt.Sprintf("https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esearch.fcgi?db=pubmed&term=%s&retmax=%d&retmode=json",
		url.QueryEscape(query), t.param.TopN)

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var searchResult map[string]interface{}
	if err := json.Unmarshal(body, &searchResult); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	ids := []string{}
	if esearchresult, ok := searchResult["esearchresult"].(map[string]interface{}); ok {
		if idlist, ok := esearchresult["idlist"].([]interface{}); ok {
			for _, id := range idlist {
				if s, ok := id.(string); ok {
					ids = append(ids, s)
				}
			}
		}
	}

	if len(ids) == 0 {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	// Step 2: Fetch summaries
	fetchURL := fmt.Sprintf("https://eutils.ncbi.nlm.nih.gov/entrez/eutils/esummary.fcgi?db=pubmed&id=%s&retmode=json",
		strings.Join(ids, ","))

	body, err = doHTTPGet(fetchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var fetchResult map[string]interface{}
	if err := json.Unmarshal(body, &fetchResult); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results := []interface{}{}
	if result, ok := fetchResult["result"].(map[string]interface{}); ok {
		for _, id := range ids {
			if article, ok := result[id].(map[string]interface{}); ok {
				results = append(results, map[string]interface{}{
					"uid":     id,
					"title":   article["title"],
					"source":  article["source"],
					"pubdate": article["pubdate"],
				})
			}
		}
	}

	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("https://pubmed.ncbi.nlm.nih.gov/%v", m["uid"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("Title: %v\nSource: %v\nPubDate: %v", m["title"], m["source"], m["pubdate"])
			}
			return ""
		},
		nil,
	)

	return t.OutputAll(), nil
}

func (t *PubMed) Thoughts() string {
	return fmt.Sprintf("Looking for scholarly papers on `%v`, prioritising reputable sources.", t.Param.Inputs["query"])
}

// ================== GoogleScholar (via SerpAPI) ==================

type GoogleScholarParam struct {
	*ToolParamBase
	APIKey  string `json:"api_key"`
	TopN    int    `json:"top_n"`
	SortBy  string `json:"sort_by"`
	Patents bool   `json:"patents"`
}

func NewGoogleScholarParam() *GoogleScholarParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "google_scholar_search",
		Description: "Google Scholar provides a simple way to broadly search for scholarly literature across many disciplines.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keyword to execute with Google Scholar.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &GoogleScholarParam{ToolParamBase: base, TopN: 12, SortBy: "relevance", Patents: true}
}

type GoogleScholar struct {
	*ToolBase
	param *GoogleScholarParam
}

func NewGoogleScholar(canvas ToolCanvasInterface, id string, param *GoogleScholarParam) *GoogleScholar {
	return &GoogleScholar{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *GoogleScholar) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("GoogleScholar processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	if t.param.APIKey == "" {
		t.SetOutput("_ERROR", "SerpAPI API key is required for Google Scholar")
		return t.OutputAll(), fmt.Errorf("SerpAPI API key is required")
	}

	// Use SerpAPI for Google Scholar
	searchURL := fmt.Sprintf("https://serpapi.com/search.json?engine=google_scholar&q=%s&api_key=%s&num=%d",
		url.QueryEscape(query), t.param.APIKey, t.param.TopN)

	body, err := doHTTPGet(searchURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	results, _ := result["organic_results"].([]interface{})
	t.RetrieveChunks(results,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["title"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["link"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["snippet"])
			}
			return ""
		},
		nil,
	)

	t.SetOutput("json", results)
	return t.OutputAll(), nil
}

func (t *GoogleScholar) Thoughts() string {
	return fmt.Sprintf("Looking for scholarly papers on `%v`, prioritising reputable sources.", t.Param.Inputs["query"])
}
