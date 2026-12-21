package httpclient

import (
	"ChromeBot/utils"
	"fmt"
	"strings"

	gt "github.com/mangenotwork/gathertool"
)

// http 的相关操作

type HttpReq struct {
	Method  string
	Url     string
	Body    []byte
	Header  gt.Header
	Ctype   string
	Cookie  gt.Cookie
	Timeout gt.ReqTimeOut
	Proxy   gt.ProxyUrl
	Stress  int
	Save    string
}

type HttpResult struct {
	Code    int
	Body    []byte
	Header  string
	Cookie  string
	ReqTime string // 请求的时间
	Error   error
}

func (req *HttpReq) Do() *HttpResult {
	// 空 URL 会让 gathertool 内部 urlStr panic("url is null")，这里提前返回错误。
	if strings.TrimSpace(req.Url) == "" {
		return &HttpResult{
			Code:  0,
			Error: fmt.Errorf("请求url不能为空"),
		}
	}

	arg := make([]interface{}, 0)
	if req.Header != nil && len(req.Header) > 0 {
		arg = append(arg, req.Header)
	}
	if req.Cookie != nil && len(req.Cookie) > 0 {
		arg = append(arg, req.Cookie)
	}
	if req.Timeout > 0 {
		arg = append(arg, req.Timeout)
	}
	if len(req.Proxy) > 0 {
		arg = append(arg, req.Proxy)
	}

	var ctx *gt.Context
	var err error

	if req.Stress > 0 {
		// 并发请求
		sum := int64(req.Stress)
		total := sum / 2
		if total < 1 {
			total = 1
		}
		stressObj := gt.NewTestUrl(req.Url, req.Method, sum, int(total))
		stressObj.Run()

	} else {

		switch req.Method {
		case "get":
			ctx, err = gt.Get(req.Url, arg...)

		case "post":
			ctx, err = gt.Post(req.Url, req.Body, req.Ctype, arg...)

		case "put":
			ctx, err = gt.Put(req.Url, req.Body, req.Ctype, arg...)

		case "delete":
			ctx, err = gt.Delete(req.Url, arg...)

		case "options":
			ctx, err = gt.Options(req.Url, arg...)

		case "head":
			// gathertool 已提供 HEAD，避免退化为 GET 下载完整响应体。
			ctx, err = gt.Head(req.Url, arg...)

		case "patch":
			// gathertool.Patch 不发送 body，这里用通用 Request 发起带 body 的 PATCH。
			ctx, err = gt.Request(req.Url, "PATCH", req.Body, req.Ctype, arg...)
			if err == nil && ctx != nil && ctx.Err != nil {
				err = ctx.Err
			}

		default:
			return &HttpResult{
				Code:  0,
				Error: fmt.Errorf("不支持的请求方法: %s", req.Method),
			}

		}
	}

	if err != nil {
		utils.Debug("[ERROR]请求失败err = ", err)
		return &HttpResult{
			Code:  0, // 0为错误
			Error: err,
		}
	}
	if ctx != nil {
		utils.Debug("返回code ", ctx.StateCode)
		utils.Debug("返回body ", string(ctx.RespBody))
		return &HttpResult{
			Code:    ctx.StateCode,
			Body:    ctx.RespBody,
			ReqTime: ctx.Ms.String(),
			Header:  gt.Any2String(ctx.Resp.Header),
		}
	}

	return &HttpResult{
		Code:  0, // 0为错误
		Error: fmt.Errorf("没有请求成功"),
	}
}
