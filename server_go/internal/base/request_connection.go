package base

import (
	"context"
	"net"
)

type requestConnectionContextKey struct{}

// RequestConnectionContext 保存服务器接入的真实连接，不设置全站读取期限。
// 仅用于 HTTP/1 局部正文保护无法控制 writer 时安全拒绝并中止连接收尾读取。
func RequestConnectionContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, requestConnectionContextKey{}, conn)
}

func requestConnection(ctx context.Context) net.Conn {
	conn, _ := ctx.Value(requestConnectionContextKey{}).(net.Conn)
	return conn
}
