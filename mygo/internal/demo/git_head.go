package demo

import "sync"

var routerHeadCache struct {
	once  sync.Once
	files map[string]string
}

func routerHeadSnapshot() map[string]string {
	routerHeadCache.once.Do(func() { routerHeadCache.files = gitRouterHeadContent() })
	return routerHeadCache.files
}

// HeadOf 返回演示项目里某个文件在 HEAD 的内容(没有记录 = 与工作区相同)。
func HeadOf(path string) (string, bool) {
	content, found := routerHeadSnapshot()[path]
	return content, found
}
