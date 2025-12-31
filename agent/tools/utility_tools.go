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
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/smtp"
	"net/url"
	"ragflow/common"
	"strings"
)

// ================== CodeExec ==================

type CodeExecParam struct {
	*ToolParamBase
	Lang       string                 `json:"lang"`
	Script     string                 `json:"script"`
	Arguments  map[string]interface{} `json:"arguments"`
	SandboxURL string                 `json:"sandbox_url"`
}

func NewCodeExecParam() *CodeExecParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "execute_code",
		Description: "This tool has a sandbox that can execute code written in 'Python'/'Javascript'. It receives a piece of code and returns a JSON string.",
		Parameters: map[string]ToolParameter{
			"lang": {
				Type:        "string",
				Description: "The programming language of this piece of code.",
				Enum:        []string{"python", "javascript"},
				Required:    true,
			},
			"script": {
				Type:        "string",
				Description: "A piece of code in right format. There MUST be main function.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	base.Outputs["result"] = map[string]interface{}{"value": "", "type": "string"}
	return &CodeExecParam{
		ToolParamBase: base,
		Lang:          "python",
		Script:        `def main(arg1: str, arg2: str) -> dict: return {"result": arg1 + arg2}`,
		Arguments:     make(map[string]interface{}),
		SandboxURL:    "localhost:9385",
	}
}

type CodeExec struct {
	*ToolBase
	param *CodeExecParam
}

func NewCodeExec(canvas ToolCanvasInterface, id string, param *CodeExecParam) *CodeExec {
	return &CodeExec{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *CodeExec) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("CodeExec processing") {
		return t.OutputAll(), nil
	}

	lang := t.param.Lang
	if v, ok := kwargs["lang"].(string); ok && v != "" {
		lang = v
	}

	script := t.param.Script
	if v, ok := kwargs["script"].(string); ok && v != "" {
		script = v
	}

	// Normalize language
	switch strings.ToLower(lang) {
	case "python", "python3":
		lang = "python"
	case "javascript", "nodejs":
		lang = "nodejs"
	}

	// Build arguments from param and kwargs
	arguments := make(map[string]interface{})
	for k, v := range t.param.Arguments {
		if kwVal, ok := kwargs[k]; ok {
			arguments[k] = kwVal
		} else if strVal, ok := v.(string); ok && t.Canvas != nil {
			arguments[k] = t.Canvas.GetVariableValue(strVal)
		} else {
			arguments[k] = v
		}
	}

	// Encode code to base64
	codeB64 := base64.StdEncoding.EncodeToString([]byte(script))

	// Build request
	reqBody, _ := json.Marshal(map[string]interface{}{
		"code_b64":  codeB64,
		"language":  lang,
		"arguments": arguments,
	})

	sandboxURL := fmt.Sprintf("http://%s/run", t.param.SandboxURL)
	body, err := doHTTPPost(sandboxURL, string(reqBody), map[string]string{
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

	if stderr, ok := result["stderr"].(string); ok && stderr != "" {
		t.SetOutput("_ERROR", stderr)
		return t.OutputAll(), fmt.Errorf(stderr)
	}

	stdout, _ := result["stdout"].(string)
	t.SetOutput("result", stdout)

	return t.OutputAll(), nil
}

func (t *CodeExec) Thoughts() string {
	return "Executing code in sandbox..."
}

// ================== GitHub ==================

type GitHubParam struct {
	*ToolParamBase
	TopN int `json:"top_n"`
}

func NewGitHubParam() *GitHubParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "github_search",
		Description: "GitHub repository search enables users to find specific repositories on the GitHub platform.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The search keywords to execute with GitHub.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &GitHubParam{ToolParamBase: base, TopN: 10}
}

type GitHub struct {
	*ToolBase
	param *GitHubParam
}

func NewGitHub(canvas ToolCanvasInterface, id string, param *GitHubParam) *GitHub {
	return &GitHub{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *GitHub) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("GitHub processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("formalized_content", "")
		return t.OutputAll(), nil
	}

	searchURL := fmt.Sprintf("https://api.github.com/search/repositories?q=%s&sort=stars&order=desc&per_page=%d",
		url.QueryEscape(query), t.param.TopN)

	body, err := doHTTPGet(searchURL, map[string]string{
		"Content-Type":         "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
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

	items, _ := result["items"].([]interface{})
	t.RetrieveChunks(items,
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["name"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v", m["html_url"])
			}
			return ""
		},
		func(r interface{}) string {
			if m, ok := r.(map[string]interface{}); ok {
				return fmt.Sprintf("%v\n stars: %v", m["description"], m["watchers"])
			}
			return ""
		},
		nil,
	)

	t.SetOutput("json", items)
	return t.OutputAll(), nil
}

func (t *GitHub) Thoughts() string {
	return fmt.Sprintf("Scanning GitHub repos related to `%v`.", t.Param.Inputs["query"])
}

// ================== Email ==================

type EmailParam struct {
	*ToolParamBase
	SMTPServer string `json:"smtp_server"`
	SMTPPort   int    `json:"smtp_port"`
	Email      string `json:"email"`
	Password   string `json:"password"`
	SenderName string `json:"sender_name"`
}

func NewEmailParam() *EmailParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "email",
		Description: "Send emails to one or multiple recipients with support for CC, BCC, and HTML content.",
		Parameters: map[string]ToolParameter{
			"to_email": {
				Type:        "string",
				Description: "The target email address.",
				Required:    true,
			},
			"cc_email": {
				Type:        "string",
				Description: "The other email addresses (comma separated).",
				Required:    false,
			},
			"content": {
				Type:        "string",
				Description: "The content of the email.",
				Required:    false,
			},
			"subject": {
				Type:        "string",
				Description: "The subject/title of the email.",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &EmailParam{ToolParamBase: base, SMTPPort: 587}
}

type Email struct {
	*ToolBase
	param *EmailParam
}

func NewEmail(canvas ToolCanvasInterface, id string, param *EmailParam) *Email {
	return &Email{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Email) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Email processing") {
		return t.OutputAll(), nil
	}

	toEmail, _ := kwargs["to_email"].(string)
	if toEmail == "" {
		t.SetOutput("success", false)
		return t.OutputAll(), nil
	}

	ccEmail, _ := kwargs["cc_email"].(string)
	subject, _ := kwargs["subject"].(string)
	if subject == "" {
		subject = "No Subject"
	}
	content, _ := kwargs["content"].(string)
	if content == "" {
		content = "No content provided"
	}

	// Build email message
	recipients := []string{toEmail}
	if ccEmail != "" {
		for _, cc := range strings.Split(ccEmail, ",") {
			cc = strings.TrimSpace(cc)
			if cc != "" {
				recipients = append(recipients, cc)
			}
		}
	}

	// Build headers
	headers := make(map[string]string)
	headers["From"] = fmt.Sprintf("%s <%s>", t.param.SenderName, t.param.Email)
	headers["To"] = toEmail
	if ccEmail != "" {
		headers["Cc"] = ccEmail
	}
	headers["Subject"] = subject
	headers["MIME-Version"] = "1.0"
	headers["Content-Type"] = "text/html; charset=UTF-8"

	// Build message
	var msg strings.Builder
	for k, v := range headers {
		msg.WriteString(fmt.Sprintf("%s: %s\r\n", k, v))
	}
	msg.WriteString("\r\n")
	msg.WriteString(content)

	// Send email
	auth := smtp.PlainAuth("", t.param.Email, t.param.Password, t.param.SMTPServer)

	addr := fmt.Sprintf("%s:%d", t.param.SMTPServer, t.param.SMTPPort)

	// Try TLS connection first
	tlsConfig := &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         t.param.SMTPServer,
	}

	conn, err := tls.Dial("tcp", addr, tlsConfig)
	if err != nil {
		// Try plain SMTP
		err = smtp.SendMail(addr, auth, t.param.Email, recipients, []byte(msg.String()))
		if err != nil {
			common.Errorf("Email error: %v", err)
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}
	} else {
		client, err := smtp.NewClient(conn, t.param.SMTPServer)
		if err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}
		defer client.Close()

		if err = client.Auth(auth); err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}

		if err = client.Mail(t.param.Email); err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}

		for _, rcpt := range recipients {
			if err = client.Rcpt(rcpt); err != nil {
				t.SetOutput("_ERROR", err.Error())
				t.SetOutput("success", false)
				return t.OutputAll(), err
			}
		}

		w, err := client.Data()
		if err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}

		_, err = w.Write([]byte(msg.String()))
		if err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}

		err = w.Close()
		if err != nil {
			t.SetOutput("_ERROR", err.Error())
			t.SetOutput("success", false)
			return t.OutputAll(), err
		}

		client.Quit()
	}

	t.SetOutput("success", true)
	return t.OutputAll(), nil
}

func (t *Email) Thoughts() string {
	return fmt.Sprintf("To: %v\nSubject: %v\nYour email is on its way—sit tight!",
		t.Param.Inputs["to_email"], t.Param.Inputs["subject"])
}

// ================== DeepL ==================

type DeepLParam struct {
	*ToolParamBase
	AuthKey    string `json:"auth_key"`
	SourceLang string `json:"source_lang"`
	TargetLang string `json:"target_lang"`
}

func NewDeepLParam() *DeepLParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "deepl_translate",
		Description: "DeepL is a translation service that provides high-quality translations between languages.",
		Parameters: map[string]ToolParameter{
			"text": {
				Type:        "string",
				Description: "The text to translate.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &DeepLParam{ToolParamBase: base, SourceLang: "ZH", TargetLang: "EN-GB"}
}

type DeepL struct {
	*ToolBase
	param *DeepLParam
}

func NewDeepL(canvas ToolCanvasInterface, id string, param *DeepLParam) *DeepL {
	return &DeepL{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *DeepL) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("DeepL processing") {
		return t.OutputAll(), nil
	}

	text, _ := kwargs["text"].(string)
	if text == "" {
		t.SetOutput("result", "")
		return t.OutputAll(), nil
	}

	if t.param.AuthKey == "" {
		t.SetOutput("_ERROR", "DeepL auth key is required")
		return t.OutputAll(), fmt.Errorf("DeepL auth key is required")
	}

	// DeepL API
	apiURL := "https://api-free.deepl.com/v2/translate"
	if !strings.HasSuffix(t.param.AuthKey, ":fx") {
		apiURL = "https://api.deepl.com/v2/translate"
	}

	formData := url.Values{}
	formData.Set("auth_key", t.param.AuthKey)
	formData.Set("text", text)
	formData.Set("source_lang", t.param.SourceLang)
	formData.Set("target_lang", t.param.TargetLang)

	body, err := doHTTPPost(apiURL, formData.Encode(), map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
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

	if translations, ok := result["translations"].([]interface{}); ok && len(translations) > 0 {
		if trans, ok := translations[0].(map[string]interface{}); ok {
			t.SetOutput("result", trans["text"])
			return t.OutputAll(), nil
		}
	}

	t.SetOutput("result", "")
	return t.OutputAll(), nil
}

func (t *DeepL) Thoughts() string {
	return "Translating text with DeepL..."
}

// ================== QWeather ==================

type QWeatherParam struct {
	*ToolParamBase
	APIKey     string `json:"api_key"`
	Lang       string `json:"lang"`
	Type       string `json:"type"`
	UserType   string `json:"user_type"`
	TimePeriod string `json:"time_period"`
}

func NewQWeatherParam() *QWeatherParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "qweather_search",
		Description: "QWeather provides weather, air quality, and life index information.",
		Parameters: map[string]ToolParameter{
			"location": {
				Type:        "string",
				Description: "The location to query weather for.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &QWeatherParam{
		ToolParamBase: base,
		Lang:          "zh",
		Type:          "weather",
		UserType:      "free",
		TimePeriod:    "now",
	}
}

type QWeather struct {
	*ToolBase
	param *QWeatherParam
}

func NewQWeather(canvas ToolCanvasInterface, id string, param *QWeatherParam) *QWeather {
	return &QWeather{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *QWeather) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("QWeather processing") {
		return t.OutputAll(), nil
	}

	location, _ := kwargs["location"].(string)
	if location == "" {
		t.SetOutput("result", "")
		return t.OutputAll(), nil
	}

	if t.param.APIKey == "" {
		t.SetOutput("_ERROR", "QWeather API key is required")
		return t.OutputAll(), fmt.Errorf("QWeather API key is required")
	}

	// Step 1: Get location ID
	geoURL := fmt.Sprintf("https://geoapi.qweather.com/v2/city/lookup?location=%s&key=%s",
		url.QueryEscape(location), t.param.APIKey)

	body, err := doHTTPGet(geoURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var geoResult map[string]interface{}
	if err := json.Unmarshal(body, &geoResult); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	if geoResult["code"] != "200" {
		errMsg := fmt.Sprintf("GeoAPI error: %v", geoResult["code"])
		t.SetOutput("_ERROR", errMsg)
		return t.OutputAll(), fmt.Errorf(errMsg)
	}

	locations, _ := geoResult["location"].([]interface{})
	if len(locations) == 0 {
		t.SetOutput("_ERROR", "Location not found")
		return t.OutputAll(), fmt.Errorf("location not found")
	}

	locationData, _ := locations[0].(map[string]interface{})
	locationID, _ := locationData["id"].(string)

	// Step 2: Get weather data
	baseURL := "https://devapi.qweather.com/v7/"
	if t.param.UserType == "paid" {
		baseURL = "https://api.qweather.com/v7/"
	}

	var weatherURL string
	switch t.param.Type {
	case "weather":
		weatherURL = fmt.Sprintf("%sweather/%s?location=%s&key=%s&lang=%s",
			baseURL, t.param.TimePeriod, locationID, t.param.APIKey, t.param.Lang)
	case "indices":
		weatherURL = fmt.Sprintf("%sindices/1d?type=0&location=%s&key=%s&lang=%s",
			baseURL, locationID, t.param.APIKey, t.param.Lang)
	case "airquality":
		weatherURL = fmt.Sprintf("%sair/now?location=%s&key=%s&lang=%s",
			baseURL, locationID, t.param.APIKey, t.param.Lang)
	default:
		weatherURL = fmt.Sprintf("%sweather/now?location=%s&key=%s&lang=%s",
			baseURL, locationID, t.param.APIKey, t.param.Lang)
	}

	body, err = doHTTPGet(weatherURL, nil)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var weatherResult map[string]interface{}
	if err := json.Unmarshal(body, &weatherResult); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	if weatherResult["code"] != "200" {
		errMsg := fmt.Sprintf("Weather API error: %v", weatherResult["code"])
		t.SetOutput("_ERROR", errMsg)
		return t.OutputAll(), fmt.Errorf(errMsg)
	}

	// Return appropriate data based on type
	switch t.param.Type {
	case "weather":
		if t.param.TimePeriod == "now" {
			t.SetOutput("result", weatherResult["now"])
		} else {
			t.SetOutput("result", weatherResult["daily"])
		}
	case "indices":
		t.SetOutput("result", weatherResult["daily"])
	case "airquality":
		t.SetOutput("result", weatherResult["now"])
	}

	t.SetOutput("json", weatherResult)
	return t.OutputAll(), nil
}

func (t *QWeather) Thoughts() string {
	return fmt.Sprintf("Getting weather for `%v`...", t.Param.Inputs["location"])
}

// ================== Crawler ==================

type CrawlerParam struct {
	*ToolParamBase
	Proxy       string `json:"proxy"`
	ExtractType string `json:"extract_type"`
}

func NewCrawlerParam() *CrawlerParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "web_crawler",
		Description: "Crawl and extract content from web pages.",
		Parameters: map[string]ToolParameter{
			"url": {
				Type:        "string",
				Description: "The URL to crawl.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &CrawlerParam{ToolParamBase: base, ExtractType: "markdown"}
}

type Crawler struct {
	*ToolBase
	param *CrawlerParam
}

func NewCrawler(canvas ToolCanvasInterface, id string, param *CrawlerParam) *Crawler {
	return &Crawler{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Crawler) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Crawler processing") {
		return t.OutputAll(), nil
	}

	targetURL, _ := kwargs["url"].(string)
	if targetURL == "" {
		t.SetOutput("result", "")
		return t.OutputAll(), nil
	}

	// Validate URL
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		t.SetOutput("_ERROR", "Invalid URL")
		return t.OutputAll(), fmt.Errorf("invalid URL")
	}

	body, err := doHTTPGet(targetURL, map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
	})
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	// Simple HTML to text extraction (basic implementation)
	content := string(body)

	// Remove script and style tags
	content = removeHTMLTags(content, "script")
	content = removeHTMLTags(content, "style")

	// For markdown type, keep more structure
	if t.param.ExtractType == "html" {
		t.SetOutput("result", string(body))
	} else {
		// Simple HTML tag removal for content/markdown
		content = strings.ReplaceAll(content, "<br>", "\n")
		content = strings.ReplaceAll(content, "<br/>", "\n")
		content = strings.ReplaceAll(content, "</p>", "\n\n")
		content = strings.ReplaceAll(content, "</div>", "\n")
		// Remove remaining HTML tags
		for strings.Contains(content, "<") && strings.Contains(content, ">") {
			start := strings.Index(content, "<")
			end := strings.Index(content[start:], ">")
			if end == -1 {
				break
			}
			content = content[:start] + content[start+end+1:]
		}
		t.SetOutput("result", strings.TrimSpace(content))
	}

	return t.OutputAll(), nil
}

func removeHTMLTags(content, tag string) string {
	for {
		startTag := "<" + tag
		endTag := "</" + tag + ">"
		startIdx := strings.Index(strings.ToLower(content), startTag)
		if startIdx == -1 {
			break
		}
		endIdx := strings.Index(strings.ToLower(content[startIdx:]), endTag)
		if endIdx == -1 {
			break
		}
		content = content[:startIdx] + content[startIdx+endIdx+len(endTag):]
	}
	return content
}

func (t *Crawler) Thoughts() string {
	return fmt.Sprintf("Crawling `%v`...", t.Param.Inputs["url"])
}
