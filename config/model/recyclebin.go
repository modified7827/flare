package model

// RecycleEntry 回收站条目：记录一次删除的完整条目快照，供恢复。
// 保留期届满或容量超限时按先进先出淘汰。
type RecycleEntry struct {
	ID         string `yaml:"id" json:"id"`
	Name       string `yaml:"name" json:"name"`
	URL        string `yaml:"link" json:"url"`
	Icon       string `yaml:"icon,omitempty" json:"icon,omitempty"`
	Desc       string `yaml:"desc,omitempty" json:"desc,omitempty"`
	Private    bool   `yaml:"private,omitempty" json:"private,omitempty"`
	Category   string `yaml:"category,omitempty" json:"category,omitempty"`
	Collection string `yaml:"collection" json:"collection"`
	DeletedAt  int64  `yaml:"deleted_at" json:"deleted_at"`
	// Source 删除来源：manual/deadlink/api/import/duplicate；空值按 manual 读取（存量数据）。
	Source string `yaml:"source,omitempty" json:"source,omitempty"`
	// CategoryName 删除时的分组名快照：原分组被删后恢复可按名复用/重建。
	CategoryName string `yaml:"category_name,omitempty" json:"category_name,omitempty"`
}
