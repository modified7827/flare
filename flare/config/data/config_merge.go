package data

import (
	yaml "go.yaml.in/yaml/v3"
)

// mappingValue 返回映射节点中指定键的值节点，非映射或缺失时返回 nil。
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// mergeSearchNodes 把补丁文档并入原有文档：未知键与注释保留，
// 已知键递归覆盖。序列按 ID 匹配合并，保护携带扩展字段的条目
// 不被整行替换丢失未知字段。（函数名保留历史命名，实则为通用合并器。）
func mergeSearchNodes(dst, src *yaml.Node) {
	if dst.Kind == yaml.MappingNode && src.Kind == yaml.MappingNode {
		for i := 0; i < len(src.Content); i += 2 {
			key, value := src.Content[i], src.Content[i+1]
			old := mappingValue(dst, key.Value)
			if old == nil {
				dst.Content = append(dst.Content, key, value)
			} else {
				mergeSearchNodes(old, value)
			}
		}
		return
	}
	if dst.Kind == yaml.SequenceNode && src.Kind == yaml.SequenceNode {
		for i, next := range src.Content {
			id := mappingValue(next, "ID")
			if id == nil {
				continue
			}
			for _, old := range dst.Content {
				oldID := mappingValue(old, "ID")
				if oldID != nil && oldID.Value == id.Value {
					mergeSearchNodes(old, next)
					src.Content[i] = old
					break
				}
			}
		}
	}
	head, line, foot := dst.HeadComment, dst.LineComment, dst.FootComment
	*dst = *src
	dst.HeadComment, dst.LineComment, dst.FootComment = head, line, foot
}
