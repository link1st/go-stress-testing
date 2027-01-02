// Package main go 实现的压测工具
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/link1st/go-stress-testing/model"
	"github.com/link1st/go-stress-testing/server"
	"github.com/link1st/go-stress-testing/server/statistics"
)

// array 自定义数组参数
type array []string

// String string
func (a *array) String() string {
	return fmt.Sprint(*a)
}

// Set arr set
func (a *array) Set(s string) error {
	*a = append(*a, s)
	return nil
}

var (
	concurrency   uint64 = 1             // 并发数
	totalNumber   uint64 = 1             // 请求数(单个并发/协程)
	debugStr             = "false"       // 是否是debug
	requestURL           = ""            // 压测的url 目前支持，http/https ws/wss
	path                 = ""            // curl文件路径 http接口压测，自定义参数设置
	verify               = ""            // verify 验证方法 在server/verify中 http 支持:statusCode、json webSocket支持:json
	headers       array                  // 自定义头信息传递给服务器
	body                 = ""            // HTTP POST方式传送数据
	maxCon               = 1             // 单个连接最大请求数
	code                 = 200           // 成功状态码
	http2                = false         // 是否开http2.0
	keepalive            = false         // 是否开启长连接
	cpuNumber            = 1             // CUP 核数，默认为一核，一般场景下单核已经够用了
	timeout       int64  = 0             // 接口超时时间
	appTimeout    int64  = 0             // 压测程序最大执行时间，默认不设置
	redirect             = true          // 是否重定向
	outputPath           = "report.html" // 测试报告输出路径
	outputFormat         = "html"        // 报告格式: html(默认) 或 md
	aiAPIEndpoint        = ""            // AI API地址(可选)
	aiAPIKey             = ""            // AI API Key(可选)
	aiModel              = ""            // AI模型名称(可选)
)

func init() {
	flag.Uint64Var(&concurrency, "c", concurrency, "并发数")
	flag.Uint64Var(&totalNumber, "n", totalNumber, "请求数(单个并发/协程)")
	flag.StringVar(&debugStr, "d", debugStr, "调试模式")
	flag.StringVar(&requestURL, "u", requestURL, "压测地址")
	flag.StringVar(&path, "p", path, "curl文件路径")
	flag.StringVar(&verify, "v", verify, "验证方法 http 支持:statusCode、json webSocket支持:json")
	flag.Var(&headers, "H", "自定义头信息传递给服务器 示例:-H 'Content-Type: application/json'")
	flag.StringVar(&body, "data", body, "HTTP POST方式传送数据")
	flag.IntVar(&maxCon, "m", maxCon, "单个host最大连接数")
	flag.IntVar(&code, "code", code, "请求成功的状态码")
	flag.BoolVar(&http2, "http2", http2, "是否开 http2.0")
	flag.BoolVar(&keepalive, "k", keepalive, "是否开启长连接")
	flag.Int64Var(&timeout, "t", timeout, "接口超时时间 单位 秒，默认为 30s")
	flag.IntVar(&cpuNumber, "cpuNumber", cpuNumber, "CUP 核数，默认为一核")
	flag.Int64Var(&appTimeout, "timeout", appTimeout, "压测程序最大执行时间 单位 秒,默认一直压测")
	flag.BoolVar(&redirect, "redirect", redirect, "是否重定向")
	flag.StringVar(&outputPath, "o", outputPath, "测试报告输出路径(默认HTML格式)")
	flag.StringVar(&outputFormat, "format", outputFormat, "报告格式: html(默认) 或 md")
	flag.StringVar(&aiAPIEndpoint, "ai-api", aiAPIEndpoint, "AI API地址或命名provider别名(可选,用于智能评分,支持nodecode/orcarouter/openrouter/anubisrouter)")
	flag.StringVar(&aiAPIKey, "ai-key", aiAPIKey, "AI API Key(可选,nodecode支持NODECODE_API_KEY环境变量,anubisrouter支持ANUBIS_ROUTER_API_KEY环境变量)")
	flag.StringVar(&aiModel, "ai-model", aiModel, "AI模型名称(可选,默认gpt-3.5-turbo,命名provider使用各自默认模型)")
	flag.Parse()
}

// main go 实现的压测工具
// 编译可执行文件
//
//go:generate go build main.go
func main() {
	runtime.GOMAXPROCS(cpuNumber)
	if concurrency == 0 || totalNumber == 0 || (requestURL == "" && path == "") {
		fmt.Printf("示例: go run main.go -c 1 -n 1 -u https://www.baidu.com/ \n")
		fmt.Printf("压测地址或curl路径必填 \n")
		fmt.Printf("当前请求参数: -c %d -n %d -d %v -u %s \n", concurrency, totalNumber, debugStr, requestURL)
		flag.Usage()
		return
	}
	debug := strings.ToLower(debugStr) == "true"
	request, err := model.NewRequest(requestURL, verify, code, time.Duration(timeout)*time.Second, debug, path, headers,
		body, maxCon, http2, keepalive, redirect)
	if err != nil {
		fmt.Printf("参数不合法 %v \n", err)
		return
	}
	fmt.Printf("\n 开始启动  并发数:%d 请求数:%d 请求参数: \n", concurrency, totalNumber)
	request.Print()

	// 设置报告输出路径和格式
	statistics.OutputPath = outputPath
	statistics.OutputFormat = outputFormat
	statistics.SuccessCode = code // 成功状态码
	// 设置AI配置
	if aiAPIEndpoint != "" {
		// Resolve named-provider aliases (e.g. nodecode/orcarouter/openrouter/anubisrouter) to real endpoints
		statistics.AIAPIEndpoint = statistics.ResolveAIEndpoint(aiAPIEndpoint)
		statistics.AIAPIKey = statistics.ResolveAIAPIKey(statistics.AIAPIEndpoint, aiAPIKey)
		if aiModel != "" {
			statistics.AIModel = aiModel
		} else if m := statistics.ResolveAIModel(statistics.AIAPIEndpoint); m != "" {
			// Use the provider default model when -ai-model is not explicitly set
			statistics.AIModel = m
		}
	}
	statistics.InitReportData(requestURL, concurrency)

	// 开始处理
	ctx := context.Background()
	if appTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(appTimeout)*time.Second)
		defer cancel()
		deadline, ok := ctx.Deadline()
		if ok {
			fmt.Printf(" deadline %s", deadline)
		}
	}

	// 处理 ctrl+c 信号
	ctx, cancelFunc := context.WithCancel(ctx)
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, syscall.SIGINT)
		<-c
		cancelFunc()
	}()
	server.Dispose(ctx, concurrency, totalNumber, request)
	return
}
