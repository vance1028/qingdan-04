// Package seed is the catalogue library the pipeline ships with.
//
// Two catalogues, both for the same product. The first is a real one: it breaks the
// policy in four different ways, its advisory mirror needs one warm-up attempt, and it
// carries the version pairs that only come out right when versions are ordered as
// numbers. The second is the control: nothing on it breaks the policy and its mirror is
// warm, so a run over it walks the whole plan and refuses nothing.
//
// The catalogues are written in the text form internal/parse reads, so the parser is
// exercised by the library itself rather than only by its own tests.
package seed

import (
	"qingdan/internal/errs"
	"qingdan/internal/parse"
)

// The ids the catalogues are known by.
const (
	// IDMain is the live catalogue of the settlement gateway.
	IDMain = "main"
	// IDClean is the control catalogue, which satisfies the policy.
	IDClean = "clean"
)

// bodyMain is the live catalogue.
//
// The two version pairs that matter: acme/httpx ships 1.10.0 against a fix at 1.9.0,
// so it is already past the fix and must not be reported; acme/jsonx ships 2.0.0
// against a fix at 10.0.0, so it is far short of the fix and must be reported. Written
// out as text the two pairs order the other way round, which is exactly what makes them
// worth having in the library.
const bodyMain = `# 结算网关的软件物料清单巡检目录
product   | 结算网关 settle-gateway
generated | 2026-08-17 09:00:00 +08:00
mirror    | 华东镜像 | 1

component | acme/httpx    | 1.10.0  | direct   | Apache-2.0   | 铜雀科技
component | acme/jsonx    | 2.0.0   | direct   | MIT          | 铜雀科技
component | beta/cachex   | 0.9.3   | indirect | MIT          | 白露开源
component | beta/queue    | 1.4.2   | direct   | GPL-3.0      | 白露开源
component | ceph/objs     | 3.2.1   | indirect | BSD-3-Clause | 青云仓储
component | delta/authn   | 1.2.0   | direct   | Apache-2.0   | 灰石代维
component | delta/crypto  | 0.14.7  | indirect | MPL-2.0      | 长风密码
component | echo/proto    | 1.0.0   | indirect | Apache-2.0   | 铜雀科技
component | foxa/logx     | 2.11.4  | indirect | MIT          | 白露开源
component | gamma/tracer  | 0.3.0   | indirect | Apache-2.0   | 青云仓储
component | helix/sqlx    | 1.7.9   | direct   | MIT          | 长风密码
component | iota/tlsx     | 4.0.2   | direct   | Apache-2.0   | 铜雀科技

advisory  | A-2601 | acme/httpx   | 1.0.0  | 1.9.0   | high     | 请求头解析越界
advisory  | A-2602 | acme/jsonx   | 1.0.0  | 10.0.0  | critical | 反序列化可远程执行
advisory  | A-2603 | beta/cachex  | 0.9.0  | 0.9.5   | medium   | 缓存穿透可放大
advisory  | A-2604 | delta/crypto | 0.14.0 | 0.15.0  | high     | 随机数可预测
advisory  | A-2605 | helix/sqlx   | 1.0.0  | 1.12.0  | medium   | 拼接查询可注入
advisory  | A-2606 | foxa/logx    | 2.0.0  | 2.11.0  | low      | 日志可能带出令牌
advisory  | A-2607 | zulu/absent  | 1.0.0  | 2.0.0   | high     | 本清单未使用的组件
advisory  | A-2608 | iota/tlsx    | 4.0.0  | 4.0.3   | critical | 证书校验可绕过

waiver    | W-01 | A-2603 | beta/cachex  | 2026-12-31 23:59:59 +08:00 | 张磊 | 已加限流并留观
waiver    | W-02 | A-2604 | delta/crypto | 2026-06-30 23:59:59 +08:00 | 李明 | 已排期升级
waiver    | W-03 | A-2607 | zulu/absent  | 2026-12-31 23:59:59 +08:00 | 王芳 | 预留给下个版本

ban       | GPL-3.0
worst     | high
stale     | 3
supplier  | 铜雀科技
supplier  | 白露开源
supplier  | 青云仓储
supplier  | 长风密码
`

// bodyClean is the control catalogue: it satisfies the policy and its mirror is warm.
const bodyClean = `# 结算网关的合规基线目录
product   | 结算网关 settle-gateway 合规基线
generated | 2026-08-17 09:00:00 +08:00
mirror    | 本地镜像 | 0

component | acme/httpx    | 1.10.0  | direct   | Apache-2.0   | 铜雀科技
component | acme/jsonx    | 10.1.0  | direct   | MIT          | 铜雀科技
component | beta/cachex   | 0.9.6   | indirect | MIT          | 白露开源
component | ceph/objs     | 3.2.1   | indirect | BSD-3-Clause | 青云仓储
component | delta/crypto  | 0.15.1  | indirect | MPL-2.0      | 长风密码
component | helix/sqlx    | 1.12.0  | direct   | MIT          | 长风密码
component | iota/tlsx     | 4.0.3   | direct   | Apache-2.0   | 铜雀科技

advisory  | A-2601 | acme/httpx   | 1.0.0  | 1.9.0   | high     | 请求头解析越界
advisory  | A-2602 | acme/jsonx   | 1.0.0  | 10.0.0  | critical | 反序列化可远程执行
advisory  | A-2605 | helix/sqlx   | 1.0.0  | 1.12.0  | medium   | 拼接查询可注入
advisory  | A-2608 | iota/tlsx    | 4.0.0  | 4.0.3   | critical | 证书校验可绕过

ban       | GPL-3.0
worst     | high
stale     | 3
supplier  | 铜雀科技
supplier  | 白露开源
supplier  | 青云仓储
supplier  | 长风密码
`

// header is one catalogue in the library.
type header struct {
	id   string
	body string
}

// headers is the library, in the order the pipeline lists it.
var headers = []header{
	{IDMain, bodyMain},
	{IDClean, bodyClean},
}

// Library builds every catalogue the pipeline ships with.
func Library() ([]parse.Set, error) {
	out := make([]parse.Set, 0, len(headers))
	for _, one := range headers {
		set, err := parse.Read(one.id, one.body)
		if err != nil {
			return nil, errs.Wrap(errs.CodeInternal, err, "内置目录 %s 有问题", one.id)
		}
		out = append(out, set)
	}
	return out, nil
}

// IDs lists the ids of the catalogues the pipeline ships with.
func IDs() []string {
	out := make([]string, 0, len(headers))
	for _, one := range headers {
		out = append(out, one.id)
	}
	return out
}

// Find looks one catalogue up by id.
func Find(id string) (parse.Set, error) {
	all, err := Library()
	if err != nil {
		return parse.Set{}, err
	}
	for _, set := range all {
		if set.Bill.ID == id {
			return set, nil
		}
	}
	return parse.Set{}, errs.New(errs.CodeNotFound,
		"没有名为 %q 的目录，可用的是 %v", id, IDs())
}

// Count is how many catalogues the library holds.
func Count() int {
	return len(headers)
}
