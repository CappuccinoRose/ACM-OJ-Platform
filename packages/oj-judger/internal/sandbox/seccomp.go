package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
)

// ValidateSeccompProfile 校验自定义 seccomp 配置必须为默认拒绝。
// 路径必须是 Docker 守护进程可见的宿主路径；引擎容器部署时需两边挂载一致。
func ValidateSeccompProfile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read seccomp profile: %w", err)
	}
	var profile struct {
		DefaultAction string `json:"defaultAction"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		return fmt.Errorf("parse seccomp profile: %w", err)
	}
	if profile.DefaultAction != "SCMP_ACT_ERRNO" {
		return fmt.Errorf("seccomp profile must default deny (SCMP_ACT_ERRNO), got %q", profile.DefaultAction)
	}
	return nil
}
