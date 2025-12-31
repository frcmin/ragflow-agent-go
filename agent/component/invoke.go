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

package component

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// InvokeParam defines parameters for the Invoke component
type InvokeParam struct {
	*ComponentParamBase
	Proxy     string                   `json:"proxy"`
	Headers   string                   `json:"headers"`
	Method    string                   `json:"method"`
	Variables []map[string]interface{} `json:"variables"`
	URL       string                   `json:"url"`
	Timeout   int                      `json:"timeout"`
	CleanHTML bool                     `json:"clean_html"`
	DataType  string                   `json:"datatype"`
}

// NewInvokeParam creates a new InvokeParam
func NewInvokeParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["proxy"] = ""
	base.Inputs["headers"] = ""
	base.Inputs["method"] = "get"
	base.Inputs["variables"] = []interface{}{}
	base.Inputs["url"] = ""
	base.Inputs["timeout"] = 60
	base.Inputs["clean_html"] = false
	base.Inputs["datatype"] = "json"
	return base
}

// Check validates the parameters
func (p *InvokeParam) Check() error {
	validMethods := []interface{}{"get", "post", "put"}
	if err := p.ComponentParamBase.CheckValidValue(strings.ToLower(p.Method), "Type of content from the crawler", validMethods); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckEmpty(p.URL, "End point URL"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckPositiveInteger(p.Timeout, "Timeout time in second"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckBoolean(p.CleanHTML, "Clean HTML"); err != nil {
		return err
	}
	validDataTypes := []interface{}{"json", "formdata"}
	if err := p.ComponentParamBase.CheckValidValue(strings.ToLower(p.DataType), "Data post type", validDataTypes); err != nil {
		return err
	}
	return nil
}

// Invoke component implements HTTP API invocation
type Invoke struct {
	*ComponentBase
	param *InvokeParam
}

// NewInvoke creates a new Invoke component
func NewInvoke(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &InvokeParam{
		ComponentParamBase: param,
		Method:             "get",
		Timeout:            60,
		CleanHTML:          false,
		DataType:           "json",
	}

	// Load extended fields from param
	if v, ok := param.Inputs["proxy"]; ok {
		if s, ok := v.(string); ok {
			extended.Proxy = s
		}
	}
	if v, ok := param.Inputs["headers"]; ok {
		if s, ok := v.(string); ok {
			extended.Headers = s
		}
	}
	if v, ok := param.Inputs["method"]; ok {
		if s, ok := v.(string); ok {
			extended.Method = s
		}
	}
	if v, ok := param.Inputs["variables"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if m, ok := item.(map[string]interface{}); ok {
					extended.Variables = append(extended.Variables, m)
				}
			}
		}
	}
	if v, ok := param.Inputs["url"]; ok {
		if s, ok := v.(string); ok {
			extended.URL = s
		}
	}
	if v, ok := param.Inputs["timeout"]; ok {
		if i, ok := v.(float64); ok {
			extended.Timeout = int(i)
		}
	}
	if v, ok := param.Inputs["clean_html"]; ok {
		if b, ok := v.(bool); ok {
			extended.CleanHTML = b
		}
	}
	if v, ok := param.Inputs["datatype"]; ok {
		if s, ok := v.(string); ok {
			extended.DataType = s
		}
	}

	base := NewComponentBase(canvas, id, param, "Invoke")
	return &Invoke{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the Invoke component
func (c *Invoke) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Invoke processing") {
		return c.outputAll(), nil
	}

	// Build args from variables
	args := make(map[string]string)
	for _, para := range c.param.Variables {
		key, _ := para["key"].(string)
		if value, ok := para["value"].(string); ok && value != "" {
			args[key] = value
		} else if ref, ok := para["ref"].(string); ok {
			val := c.Canvas.GetVariableValue(ref)
			if s, ok := val.(string); ok {
				args[key] = s
			} else if val != nil {
				data, _ := json.Marshal(val)
				args[key] = string(data)
			}
		}
	}

	// Process URL
	urlStr := strings.TrimSpace(c.param.URL)

	// Replace variables in URL
	re := regexp.MustCompile(`\{([a-zA-Z_][a-zA-Z0-9_.@-]*)\}`)
	urlStr = re.ReplaceAllStringFunc(urlStr, func(match string) string {
		varName := match[1 : len(match)-1]
		val := c.Canvas.GetVariableValue(varName)
		if val != nil {
			if s, ok := val.(string); ok {
				return s
			}
			return ""
		}
		return ""
	})

	// Ensure URL has protocol
	if !strings.HasPrefix(urlStr, "http") {
		urlStr = "http://" + urlStr
	}

	method := strings.ToLower(c.param.Method)

	// Parse headers
	headers := make(map[string]string)
	if c.param.Headers != "" {
		var h map[string]string
		if err := json.Unmarshal([]byte(c.param.Headers), &h); err == nil {
			headers = h
		}
	}

	// Create HTTP client
	client := &http.Client{
		Timeout: time.Duration(c.param.Timeout) * time.Second,
	}

	// Retry loop
	var lastErr error
	for i := 0; i <= c.Param.MaxRetries; i++ {
		if c.CheckIfCanceled("Invoke processing") {
			return c.outputAll(), nil
		}

		var req *http.Request
		var err error

		switch method {
		case "get":
			u, _ := url.Parse(urlStr)
			q := u.Query()
			for k, v := range args {
				q.Set(k, v)
			}
			u.RawQuery = q.Encode()
			req, err = http.NewRequestWithContext(ctx, "GET", u.String(), nil)

		case "post", "put":
			var body io.Reader
			if strings.ToLower(c.param.DataType) == "json" {
				jsonData, _ := json.Marshal(args)
				body = strings.NewReader(string(jsonData))
				headers["Content-Type"] = "application/json"
			} else {
				form := url.Values{}
				for k, v := range args {
					form.Set(k, v)
				}
				body = strings.NewReader(form.Encode())
				headers["Content-Type"] = "application/x-www-form-urlencoded"
			}

			httpMethod := strings.ToUpper(method)
			req, err = http.NewRequestWithContext(ctx, httpMethod, urlStr, body)
		}

		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(c.Param.DelayAfterError) * time.Second)
			continue
		}

		// Set headers
		for k, v := range headers {
			req.Header.Set(k, v)
		}

		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(c.Param.DelayAfterError) * time.Second)
			continue
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(resp.Body)
		result := string(bodyBytes)

		if c.param.CleanHTML {
			// TODO: Implement HTML cleaning
			result = cleanHTML(result)
		}

		c.SetOutput("result", result)
		return c.outputAll(), nil
	}

	if lastErr != nil {
		c.SetOutput("_ERROR", lastErr.Error())
	}

	return c.outputAll(), lastErr
}

// cleanHTML removes HTML tags from text
func cleanHTML(html string) string {
	// Simple HTML tag removal
	re := regexp.MustCompile(`<[^>]*>`)
	text := re.ReplaceAllString(html, "")
	// Clean up whitespace
	text = regexp.MustCompile(`\s+`).ReplaceAllString(text, " ")
	return strings.TrimSpace(text)
}

// Thoughts returns the component's thinking status
func (c *Invoke) Thoughts() string {
	return "Waiting for the server respond..."
}

func (c *Invoke) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
