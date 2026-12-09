package clickhousefixture

import (
	"testing"

	chproto "github.com/ClickHouse/ch-go/proto"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/column"
	"github.com/ClickHouse/clickhouse-go/v2/lib/proto"
)

func HTTPHello(t testing.TB, version string) []byte {
	t.Helper()
	hello := proto.NewBlock()
	for _, field := range []struct{ name, kind string }{
		{"displayName()", "String"},
		{"version()", "String"},
		{"revision()", "UInt32"},
		{"serverTimezone()", "String"},
		{"toUInt8(getSetting('readonly'))", "UInt8"},
	} {
		if err := hello.AddColumn(field.name, column.Type(field.kind)); err != nil {
			t.Fatal(err)
		}
	}
	if err := hello.Append("fixture", version, uint32(clickhouse.ClientTCPProtocolVersion), "UTC", uint8(0)); err != nil {
		t.Fatal(err)
	}
	var payload chproto.Buffer
	if err := hello.Encode(&payload, clickhouse.ClientTCPProtocolVersion); err != nil {
		t.Fatal(err)
	}
	return payload.Buf
}
