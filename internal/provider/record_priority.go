package provider

import (
	"fmt"
	"strconv"
	"strings"
)

// splitPriorityContent 将部分厂商放在记录值中的 MX/SRV 优先级拆成 Priority 与剩余内容。
func splitPriorityContent(recordType, content string) (int, string) {
	t := strings.ToUpper(strings.TrimSpace(recordType))
	if t != "MX" && t != "SRV" {
		return 0, content
	}
	fields := strings.Fields(strings.TrimSpace(content))
	if len(fields) < 2 {
		return 0, content
	}
	priority, err := strconv.Atoi(fields[0])
	if err != nil || priority < 0 {
		return 0, content
	}
	return priority, strings.Join(fields[1:], " ")
}

func joinPriorityContent(recordType string, priority int, content string) string {
	t := strings.ToUpper(strings.TrimSpace(recordType))
	content = strings.TrimSpace(content)
	if (t != "MX" && t != "SRV") || priority <= 0 {
		return content
	}
	fields := strings.Fields(content)
	if len(fields) > 0 {
		if first, err := strconv.Atoi(fields[0]); err == nil && first == priority {
			return content
		}
	}
	return fmt.Sprintf("%d %s", priority, content)
}
