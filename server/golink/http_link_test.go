// Package golink HTTP 请求测试
package golink

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"testing"
)

// newResponse 构造一个带 Content-Encoding 的响应
func newResponse(encoding string, body io.Reader) *http.Response {
	header := http.Header{}
	if encoding != "" {
		header.Set("Content-Encoding", encoding)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     header,
		Body:       io.NopCloser(body),
	}
}

// TestGetBodyGzipInvalid 响应头声明 gzip 但 body 不是合法 gzip（空 body 或损坏数据）时，
// 应该返回错误，而不是 panic
func TestGetBodyGzipInvalid(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "空body", body: ""},
		{name: "非gzip数据", body: "not gzip data"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("getBody panic: %v", r)
				}
			}()
			body, err := getBody(newResponse("gzip", strings.NewReader(tt.body)))
			if err == nil {
				t.Fatalf("期望返回错误, 实际 body=%q", body)
			}
		})
	}
}

// TestGetBody 正常读取 gzip 和未压缩的响应
func TestGetBody(t *testing.T) {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	body, err := getBody(newResponse("gzip", &buf))
	if err != nil || string(body) != "hello" {
		t.Fatalf("gzip body=%q err=%v", body, err)
	}
	body, err = getBody(newResponse("", strings.NewReader("plain")))
	if err != nil || string(body) != "plain" {
		t.Fatalf("plain body=%q err=%v", body, err)
	}
}
