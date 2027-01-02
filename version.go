package main

import "anyzone/internal/service"

// AppVersion 应用编译版本号，CI 编译时可通过 -ldflags "-X main.AppVersion=x.y.z" 动态覆盖
var AppVersion = "3.0.0"

func init() {
	service.SetVersion(AppVersion)
}
