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
	"fmt"
	"net/url"
	"strings"
)

// ================== YahooFinance ==================

type YahooFinanceParam struct {
	*ToolParamBase
	Info         bool `json:"info"`
	History      bool `json:"history"`
	Financials   bool `json:"financials"`
	BalanceSheet bool `json:"balance_sheet"`
	CashFlow     bool `json:"cash_flow_statement"`
	News         bool `json:"news"`
}

func NewYahooFinanceParam() *YahooFinanceParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "yahoo_finance",
		Description: "Yahoo Finance provides access to real-time and historical stock market data, including price quotes, company profiles, and financial news.",
		Parameters: map[string]ToolParameter{
			"stock_code": {
				Type:        "string",
				Description: "The stock code or company name.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &YahooFinanceParam{
		ToolParamBase: base,
		Info:          true,
		History:       false,
		Financials:    false,
		BalanceSheet:  false,
		CashFlow:      false,
		News:          true,
	}
}

type YahooFinance struct {
	*ToolBase
	param *YahooFinanceParam
}

func NewYahooFinance(canvas ToolCanvasInterface, id string, param *YahooFinanceParam) *YahooFinance {
	return &YahooFinance{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *YahooFinance) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("YahooFinance processing") {
		return t.OutputAll(), nil
	}

	stockCode, _ := kwargs["stock_code"].(string)
	if stockCode == "" {
		t.SetOutput("report", "")
		return t.OutputAll(), nil
	}

	// Use Yahoo Finance API via RapidAPI or direct endpoints
	// For simplicity, we'll use the quoteSummary endpoint
	searchURL := fmt.Sprintf("https://query1.finance.yahoo.com/v10/finance/quoteSummary/%s?modules=price,summaryDetail,financialData",
		url.QueryEscape(stockCode))

	body, err := doHTTPGet(searchURL, map[string]string{
		"User-Agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36",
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

	// Extract and format report
	var report strings.Builder
	if quoteSummary, ok := result["quoteSummary"].(map[string]interface{}); ok {
		if results, ok := quoteSummary["result"].([]interface{}); ok && len(results) > 0 {
			data := results[0].(map[string]interface{})

			if t.param.Info {
				if price, ok := data["price"].(map[string]interface{}); ok {
					report.WriteString("# Price Information\n")
					if name, ok := price["longName"].(string); ok {
						report.WriteString(fmt.Sprintf("Name: %s\n", name))
					}
					if currency, ok := price["currency"].(string); ok {
						report.WriteString(fmt.Sprintf("Currency: %s\n", currency))
					}
					if regularMarketPrice, ok := price["regularMarketPrice"].(map[string]interface{}); ok {
						if raw, ok := regularMarketPrice["raw"].(float64); ok {
							report.WriteString(fmt.Sprintf("Price: %.2f\n", raw))
						}
					}
					report.WriteString("\n")
				}
			}

			if t.param.Financials {
				if financialData, ok := data["financialData"].(map[string]interface{}); ok {
					report.WriteString("# Financial Data\n")
					if revenue, ok := financialData["totalRevenue"].(map[string]interface{}); ok {
						if raw, ok := revenue["raw"].(float64); ok {
							report.WriteString(fmt.Sprintf("Total Revenue: %.0f\n", raw))
						}
					}
					if profit, ok := financialData["grossProfits"].(map[string]interface{}); ok {
						if raw, ok := profit["raw"].(float64); ok {
							report.WriteString(fmt.Sprintf("Gross Profits: %.0f\n", raw))
						}
					}
					report.WriteString("\n")
				}
			}
		}
	}

	t.SetOutput("report", report.String())
	t.SetOutput("json", result)
	return t.OutputAll(), nil
}

func (t *YahooFinance) Thoughts() string {
	return fmt.Sprintf("Pulling live financial data for `%v`.", t.Param.Inputs["stock_code"])
}

// ================== Jin10 (Chinese Financial News) ==================

type Jin10Param struct {
	*ToolParamBase
	SecretKey    string `json:"secret_key"`
	Type         string `json:"type"`
	FlashType    string `json:"flash_type"`
	CalendarType string `json:"calendar_type"`
	CalendarData string `json:"calendar_datatype"`
	SymbolsType  string `json:"symbols_type"`
	SymbolsData  string `json:"symbols_datatype"`
}

func NewJin10Param() *Jin10Param {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "jin10_data",
		Description: "Jin10 provides real-time financial news, economic calendars, and market data for Chinese markets.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The query or filter for Jin10 data.",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &Jin10Param{
		ToolParamBase: base,
		Type:          "flash",
		FlashType:     "1",
		CalendarType:  "cj",
		CalendarData:  "data",
		SymbolsType:   "GOODS",
		SymbolsData:   "symbols",
	}
}

type Jin10 struct {
	*ToolBase
	param *Jin10Param
}

func NewJin10(canvas ToolCanvasInterface, id string, param *Jin10Param) *Jin10 {
	return &Jin10{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *Jin10) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Jin10 processing") {
		return t.OutputAll(), nil
	}

	if t.param.SecretKey == "" {
		t.SetOutput("_ERROR", "Jin10 secret key is required")
		return t.OutputAll(), fmt.Errorf("Jin10 secret key is required")
	}

	headers := map[string]string{
		"secret-key": t.param.SecretKey,
	}

	var apiURL string
	switch t.param.Type {
	case "flash":
		apiURL = fmt.Sprintf("https://open-data-api.jin10.com/data-api/flash?category=%s", t.param.FlashType)
	case "calendar":
		apiURL = fmt.Sprintf("https://open-data-api.jin10.com/data-api/calendar/%s?category=%s",
			t.param.CalendarData, t.param.CalendarType)
	case "symbols":
		apiURL = fmt.Sprintf("https://open-data-api.jin10.com/data-api/%s?type=%s",
			t.param.SymbolsData, t.param.SymbolsType)
	case "news":
		apiURL = "https://open-data-api.jin10.com/data-api/news"
	default:
		apiURL = "https://open-data-api.jin10.com/data-api/flash?category=1"
	}

	body, err := doHTTPGet(apiURL, headers)
	if err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		t.SetOutput("_ERROR", err.Error())
		return t.OutputAll(), err
	}

	// Format results
	var content strings.Builder
	if data, ok := result["data"].([]interface{}); ok {
		for _, item := range data {
			if m, ok := item.(map[string]interface{}); ok {
				if t.param.Type == "flash" {
					if d, ok := m["data"].(map[string]interface{}); ok {
						content.WriteString(fmt.Sprintf("%v\n\n", d["content"]))
					}
				} else {
					jsonBytes, _ := json.MarshalIndent(m, "", "  ")
					content.WriteString(string(jsonBytes))
					content.WriteString("\n\n")
				}
			}
		}
	}

	t.SetOutput("result", content.String())
	t.SetOutput("json", result)
	return t.OutputAll(), nil
}

func (t *Jin10) Thoughts() string {
	return "Fetching Jin10 financial data..."
}

// ================== TuShare (Chinese Stock Data) ==================

type TuShareParam struct {
	*ToolParamBase
	Token     string `json:"token"`
	Src       string `json:"src"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Keyword   string `json:"keyword"`
}

func NewTuShareParam() *TuShareParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "tushare_data",
		Description: "TuShare provides Chinese stock market data, including news and financial information.",
		Parameters: map[string]ToolParameter{
			"keyword": {
				Type:        "string",
				Description: "The keyword to filter news.",
				Required:    false,
			},
		},
	}
	base.InitInputs()
	return &TuShareParam{
		ToolParamBase: base,
		Src:           "eastmoney",
	}
}

type TuShare struct {
	*ToolBase
	param *TuShareParam
}

func NewTuShare(canvas ToolCanvasInterface, id string, param *TuShareParam) *TuShare {
	return &TuShare{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *TuShare) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("TuShare processing") {
		return t.OutputAll(), nil
	}

	if t.param.Token == "" {
		t.SetOutput("_ERROR", "TuShare token is required")
		return t.OutputAll(), fmt.Errorf("TuShare token is required")
	}

	keyword := t.param.Keyword
	if v, ok := kwargs["keyword"].(string); ok && v != "" {
		keyword = v
	}

	// Build request
	reqBody, _ := json.Marshal(map[string]interface{}{
		"api_name": "news",
		"token":    t.param.Token,
		"params": map[string]interface{}{
			"src":        t.param.Src,
			"start_date": t.param.StartDate,
			"end_date":   t.param.EndDate,
		},
	})

	body, err := doHTTPPost("http://api.tushare.pro", string(reqBody), map[string]string{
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

	if code, ok := result["code"].(float64); ok && code != 0 {
		msg, _ := result["msg"].(string)
		t.SetOutput("_ERROR", msg)
		return t.OutputAll(), fmt.Errorf(msg)
	}

	// Filter by keyword if provided
	var content strings.Builder
	if data, ok := result["data"].(map[string]interface{}); ok {
		if items, ok := data["items"].([]interface{}); ok {
			for _, item := range items {
				if arr, ok := item.([]interface{}); ok && len(arr) > 0 {
					contentStr := fmt.Sprintf("%v", arr[0])
					if keyword == "" || strings.Contains(strings.ToLower(contentStr), strings.ToLower(keyword)) {
						content.WriteString(contentStr)
						content.WriteString("\n\n")
					}
				}
			}
		}
	}

	t.SetOutput("result", content.String())
	t.SetOutput("json", result)
	return t.OutputAll(), nil
}

func (t *TuShare) Thoughts() string {
	return "Fetching TuShare financial data..."
}

// ================== WenCai (Chinese Stock Analysis) ==================

type WenCaiParam struct {
	*ToolParamBase
	TopN      int    `json:"top_n"`
	QueryType string `json:"query_type"`
}

func NewWenCaiParam() *WenCaiParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "iwencai",
		Description: "iWenCai is an AI-powered Chinese stock analysis platform that provides intelligent stock selection and analysis.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The question/conditions to select stocks.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &WenCaiParam{
		ToolParamBase: base,
		TopN:          10,
		QueryType:     "stock",
	}
}

type WenCai struct {
	*ToolBase
	param *WenCaiParam
}

func NewWenCai(canvas ToolCanvasInterface, id string, param *WenCaiParam) *WenCai {
	return &WenCai{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *WenCai) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("WenCai processing") {
		return t.OutputAll(), nil
	}

	query, _ := kwargs["query"].(string)
	if query == "" {
		t.SetOutput("report", "")
		return t.OutputAll(), nil
	}

	// WenCai requires pywencai library - use HTTP API if available
	// For now, return a message indicating this requires the Python backend
	t.SetOutput("_ERROR", "WenCai requires Python pywencai library. Please use Python backend for this tool.")
	return t.OutputAll(), fmt.Errorf("WenCai not available in Go version")
}

func (t *WenCai) Thoughts() string {
	return fmt.Sprintf("Pulling live financial data for `%v`.", t.Param.Inputs["query"])
}

// ================== AkShare (Chinese Stock News) ==================

type AkShareParam struct {
	*ToolParamBase
	TopN int `json:"top_n"`
}

func NewAkShareParam() *AkShareParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "akshare_news",
		Description: "AkShare provides Chinese stock market news and data.",
		Parameters: map[string]ToolParameter{
			"symbol": {
				Type:        "string",
				Description: "The stock symbol to get news for.",
				Required:    true,
			},
		},
	}
	base.InitInputs()
	return &AkShareParam{ToolParamBase: base, TopN: 10}
}

type AkShare struct {
	*ToolBase
	param *AkShareParam
}

func NewAkShare(canvas ToolCanvasInterface, id string, param *AkShareParam) *AkShare {
	return &AkShare{ToolBase: NewToolBase(canvas, id, param.ToolParamBase), param: param}
}

func (t *AkShare) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("AkShare processing") {
		return t.OutputAll(), nil
	}

	symbol, _ := kwargs["symbol"].(string)
	if symbol == "" {
		t.SetOutput("result", "")
		return t.OutputAll(), nil
	}

	// AkShare requires Python akshare library
	// For now, return a message indicating this requires the Python backend
	t.SetOutput("_ERROR", "AkShare requires Python akshare library. Please use Python backend for this tool.")
	return t.OutputAll(), fmt.Errorf("AkShare not available in Go version")
}

func (t *AkShare) Thoughts() string {
	return fmt.Sprintf("Fetching AkShare news for `%v`.", t.Param.Inputs["symbol"])
}
