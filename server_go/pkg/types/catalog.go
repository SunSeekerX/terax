package types

import "strconv"

// CatalogItem 前端下拉/枚举目录项(与 NestJS catalog 序列化对齐)
type CatalogItem struct {
	Value      any    `json:"value"`
	Label      string `json:"label"`
	Desc       string `json:"desc,omitempty"`
	NameKey    string `json:"nameKey"`
	Selectable bool   `json:"selectable"`
}

// NewCatalogItem 构造默认可选的目录项(NameKey = "enum.<prefix>.<value>")
func NewCatalogItem(prefix string, value any, label string) CatalogItem {
	return NewCatalogItemFull(prefix, value, label, "", true)
}

// NewCatalogItemFull 构造带描述与可选状态的目录项(NameKey = "enum.<prefix>.<value>")
func NewCatalogItemFull(prefix string, value any, label, desc string, selectable bool) CatalogItem {
	key := ""
	switch v := value.(type) {
	case string:
		key = v
	case int:
		key = strconv.Itoa(v)
	case int64:
		key = strconv.FormatInt(v, 10)
	}
	return CatalogItem{
		Value:      value,
		Label:      label,
		Desc:       desc,
		NameKey:    "enum." + prefix + "." + key,
		Selectable: selectable,
	}
}
