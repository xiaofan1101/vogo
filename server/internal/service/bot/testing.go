package bot

import "testing"

// UseClientForTest 让 Default 返回的服务改用假的平台客户端，不连外网。只给测试程序用，要在发起请求之前调用。
func UseClientForTest(client platformClient) {
	if !testing.Testing() {
		panic("bot.UseClientForTest is only for test binaries")
	}
	Default().client = client
}
