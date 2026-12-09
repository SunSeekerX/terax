package catalog

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"terax_server/internal/core/contract"
)

func TestParseCatalogFilterPreservesDeepPaginationAndPreventsOverflow(t *testing.T) {
	gin.SetMode(gin.TestMode)

	makeCtx := func(rawQuery string) *gin.Context {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/terax/items?"+rawQuery, nil)
		return c
	}

	f1 := parseCatalogFilter(makeCtx("page=-3&pageSize=100000&keyword=" + strings.Repeat("显", 200)))
	if f1.Page != 1 {
		t.Fatalf("negative page must clamp to 1, got %d", f1.Page)
	}
	if f1.PageSize != maxPublicPageSize {
		t.Fatalf("oversized pageSize must clamp to %d, got %d", maxPublicPageSize, f1.PageSize)
	}
	if utf8.RuneCountInString(f1.Keyword) != maxQueryTextRunes {
		t.Fatalf("oversized keyword must clamp to %d runes, got %d", maxQueryTextRunes, utf8.RuneCountInString(f1.Keyword))
	}

	f2 := parseCatalogFilter(makeCtx("pageSize=0"))
	if f2.PageSize != 50 {
		t.Fatalf("zero pageSize must default to 50, got %d", f2.PageSize)
	}

	// #10: 超过 5,000 条窗口的合法翻页（如 page=11&pageSize=500）不得被静默截断回第 10 页
	f3 := parseCatalogFilter(makeCtx("page=11&pageSize=500"))
	if f3.Page != 11 || f3.PageSize != 500 {
		t.Fatalf("page=11&pageSize=500 must pass through without silent clamping, got page=%d pageSize=%d", f3.Page, f3.PageSize)
	}

	// 极大页码仍安全封顶且配合 paginationBounds 绝不溢出 panic
	f4 := parseCatalogFilter(makeCtx("page=9223372036854775807&pageSize=500"))
	if f4.Page != maxPublicPage || f4.PageSize != maxPublicPageSize {
		t.Fatalf("huge page expected clamp to %d/%d, got %d/%d", maxPublicPage, maxPublicPageSize, f4.Page, f4.PageSize)
	}
	if _, _, inRange := paginationBounds(f4.Page, f4.PageSize, 39318); inRange {
		t.Fatal("out-of-range page must return inRange=false instead of clamping to last page")
	}
}

func TestCanonicalFilterCacheKeyPreventsDelimiterAndFloatCollisions(t *testing.T) {
	// #11a: 参数含分隔符不得碰撞不同字段组合
	k1 := canonicalFilterCacheKey("list", contract.CatalogFilter{Brand: "foo|k=bar", Kind: ""})
	k2 := canonicalFilterCacheKey("list", contract.CatalogFilter{Brand: "foo", Kind: "bar"})
	if k1 == k2 {
		t.Fatalf("delimiter collision detected: %s", k1)
	}

	// #11b: 两位小数四舍五入后相同的浮点数必须保持独立缓存键
	p1 := canonicalFilterCacheKey("list", contract.CatalogFilter{PriceMin: 99.999})
	p2 := canonicalFilterCacheKey("list", contract.CatalogFilter{PriceMin: 100.001})
	if p1 == p2 {
		t.Fatalf("float rounding collision detected: %s", p1)
	}
}
