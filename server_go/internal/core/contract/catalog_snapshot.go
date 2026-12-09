package contract

import "context"

// CatalogSnapshotQueryPort 在同一个只读目录快照中逐批访问完整有效硬件集合。
// 仅使用 CatalogFilter 的筛选条件；Page、PageSize、SortBy 不限制扫描范围或顺序。
// visit 返回错误或 ctx 取消时终止扫描，返回错误而不返回可用的部分总数。
// visit 如需保留条目应自行管理其生命周期；调用期间不得修改已访问的条目。
type CatalogSnapshotQueryPort interface {
	ScanEffective(ctx context.Context, filter CatalogFilter, visit func([]EffectiveHardwareItem) error) (int64, error)
}
