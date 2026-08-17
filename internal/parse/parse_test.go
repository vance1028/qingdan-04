package parse

import (
	"strings"
	"testing"
	"time"

	"qingdan/internal/errs"
	"qingdan/internal/model"
)

const good = `# 一份最小的目录
product   | 结算网关
generated | 2026-08-17 09:00:00 +08:00
mirror    | 华东镜像 | 2

component | acme/httpx | 1.10.0 | direct   | Apache-2.0 | 铜雀科技
component | acme/jsonx | 2.0.0  | indirect | MIT        | 白露开源

advisory  | A-01 | acme/httpx | 1.0.0 | 1.9.0  | high     | 请求头解析越界
advisory  | A-02 | acme/jsonx | 1.0.0 | 10.0.0 | critical | 反序列化可远程执行

waiver    | W-01 | A-02 | acme/jsonx | 2026-12-31 23:59:59 +08:00 | 张磊 | 已加限流

ban       | GPL-3.0
worst     | high
stale     | 3
supplier  | 铜雀科技
supplier  | 白露开源
`

func TestReadReadsEveryKindOfRecord(t *testing.T) {
	set, err := Read("t", good)
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if set.Bill.ID != "t" {
		t.Fatalf("目录编号是 %q", set.Bill.ID)
	}
	if set.Bill.Product != "结算网关" {
		t.Fatalf("产品是 %q", set.Bill.Product)
	}
	if got, want := set.Bill.AnchorText(), "2026-08-17 09:00:00 +08:00"; got != want {
		t.Fatalf("生成时刻是 %q，应当是 %q", got, want)
	}
	if set.Bill.Len() != 2 {
		t.Fatalf("组件 %d 个，应当 2 个", set.Bill.Len())
	}
	if set.Bill.Direct() != 1 {
		t.Fatalf("直接依赖 %d 个，应当 1 个", set.Bill.Direct())
	}
	if len(set.Advisories) != 2 {
		t.Fatalf("公告 %d 条，应当 2 条", len(set.Advisories))
	}
	if len(set.Waivers) != 1 {
		t.Fatalf("豁免 %d 条，应当 1 条", len(set.Waivers))
	}
	if set.Mirror.Name != "华东镜像" || set.Mirror.Cold != 2 {
		t.Fatalf("镜像是 %q 预热 %d 次", set.Mirror.Name, set.Mirror.Cold)
	}
	if set.Policy.WorstAllowed != model.SeverityHigh {
		t.Fatalf("允许的最高严重度是 %q", set.Policy.WorstAllowed)
	}
	if set.Policy.StaleMinor != 3 {
		t.Fatalf("允许落后 %d 档，应当 3 档", set.Policy.StaleMinor)
	}
	if len(set.Policy.BannedLicenses) != 1 || set.Policy.BannedLicenses[0] != "GPL-3.0" {
		t.Fatalf("禁用许可证是 %v", set.Policy.BannedLicenses)
	}
	if len(set.Policy.KnownSuppliers) != 2 {
		t.Fatalf("备案供应方 %d 家，应当 2 家", len(set.Policy.KnownSuppliers))
	}
}

func TestReadKeepsTheOrderTheCatalogueListsThingsIn(t *testing.T) {
	set, err := Read("t", good)
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if set.Bill.Components[0].Name != "acme/httpx" || set.Bill.Components[1].Name != "acme/jsonx" {
		t.Fatalf("组件次序是 %s / %s", set.Bill.Components[0].Name, set.Bill.Components[1].Name)
	}
	if set.Advisories[0].ID != "A-01" || set.Advisories[1].ID != "A-02" {
		t.Fatalf("公告次序是 %s / %s", set.Advisories[0].ID, set.Advisories[1].ID)
	}
}

func TestReadReadsVersionsAsNumbers(t *testing.T) {
	set, err := Read("t", good)
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	httpx := set.Bill.Components[0].Version
	if httpx.Major != 1 || httpx.Minor != 10 || httpx.Patch != 0 {
		t.Fatalf("1.10.0 读成了 %d.%d.%d", httpx.Major, httpx.Minor, httpx.Patch)
	}
	jsonx := set.Advisories[1].FixedIn
	if jsonx.Major != 10 || jsonx.Minor != 0 || jsonx.Patch != 0 {
		t.Fatalf("10.0.0 读成了 %d.%d.%d", jsonx.Major, jsonx.Minor, jsonx.Patch)
	}
}

func TestReadIgnoresBlankLinesAndComments(t *testing.T) {
	body := "\n\n# 说明\n" + good + "\n   \n# 收尾\n"
	set, err := Read("t", body)
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if set.Bill.Len() != 2 {
		t.Fatalf("组件 %d 个，应当 2 个", set.Bill.Len())
	}
}

func TestReadTakesEitherLineEnding(t *testing.T) {
	set, err := Read("t", strings.ReplaceAll(good, "\n", "\r\n"))
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if set.Bill.Len() != 2 {
		t.Fatalf("组件 %d 个，应当 2 个", set.Bill.Len())
	}
	if set.Mirror.Cold != 2 {
		t.Fatalf("预热 %d 次，应当 2 次", set.Mirror.Cold)
	}
}

func TestReadFillsInWhatThePolicyLeftOut(t *testing.T) {
	body := `product   | 结算网关
generated | 2026-08-17 09:00:00 +08:00
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
`
	set, err := Read("t", body)
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if set.Policy.WorstAllowed != model.SeverityCritical {
		t.Fatalf("没写允许的最高严重度时落到 %q，应当是 %q",
			set.Policy.WorstAllowed, model.SeverityCritical)
	}
	if set.Mirror.Name != "local" || set.Mirror.Cold != 0 {
		t.Fatalf("没写镜像时落到 %q 预热 %d 次", set.Mirror.Name, set.Mirror.Cold)
	}
	if set.Policy.StaleMinor != 0 {
		t.Fatalf("没写落后档数时落到 %d，应当是 0", set.Policy.StaleMinor)
	}
}

func TestReadRefusesACatalogueMissingSomethingItMustHave(t *testing.T) {
	cases := map[string]string{
		"没有 product": `generated | 2026-08-17 09:00:00 +08:00
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
`,
		"没有 generated": `product | 结算网关
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
`,
		"一个组件也没有": `product | 结算网关
generated | 2026-08-17 09:00:00 +08:00
`,
	}
	for what, body := range cases {
		if _, err := Read("t", body); err == nil {
			t.Fatalf("%s 的目录竟然读成了", what)
		} else if got := errs.CodeOf(err); got != errs.CodeParse {
			t.Fatalf("%s：失败代码是 %s，应当是 %s", what, got, errs.CodeParse)
		}
	}
}

func TestReadNamesTheLineItGaveUpOn(t *testing.T) {
	body := `product   | 结算网关
generated | 2026-08-17 09:00:00 +08:00
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
component | acme/jsonx | 说不清  | direct | MIT        | 白露开源
`
	_, err := Read("t", body)
	if err == nil {
		t.Fatalf("版本号读不懂却读成了")
	}
	if !strings.Contains(err.Error(), "第 4 行") {
		t.Fatalf("失败没有指出第 4 行：%v", err)
	}
	if got := errs.CodeOf(err); got != errs.CodeParse {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeParse)
	}
}

func TestReadRefusesRecordsWithTheWrongNumberOfFields(t *testing.T) {
	head := `product   | 结算网关
generated | 2026-08-17 09:00:00 +08:00
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
`
	bad := []string{
		"component | acme/jsonx | 2.0.0 | direct | MIT",
		"advisory  | A-01 | acme/httpx | 1.0.0 | 1.9.0 | high",
		"waiver    | W-01 | A-01 | acme/httpx | 2026-12-31 23:59:59 +08:00 | 张磊",
		"mirror    | 华东镜像",
		"ban",
		"worst     | high | 多一个",
		"stale     | 3 | 多一个",
		"supplier  | 铜雀科技 | 多一个",
		"product   | 结算网关 | 多一个",
		"generated | 2026-08-17 09:00:00 +08:00 | 多一个",
	}
	for _, line := range bad {
		if _, err := Read("t", head+line+"\n"); err == nil {
			t.Fatalf("字段数不对的记录竟然读成了：%q", line)
		} else if got := errs.CodeOf(err); got != errs.CodeParse {
			t.Fatalf("%q：失败代码是 %s，应当是 %s", line, got, errs.CodeParse)
		}
	}
}

func TestReadRefusesWhatItDoesNotRecognise(t *testing.T) {
	head := `product   | 结算网关
generated | 2026-08-17 09:00:00 +08:00
component | acme/httpx | 1.10.0 | direct | Apache-2.0 | 铜雀科技
`
	bad := []string{
		"什么记录  | 随便",
		"component | acme/jsonx | 2.0.0 | 说不清 | MIT | 白露开源",
		"component |            | 2.0.0 | direct | MIT | 白露开源",
		"advisory  | A-01 | acme/httpx | 1.0.0 | 1.9.0 | 说不清 | 标题",
		"advisory  | A-01 | acme/httpx | 1.9.0 | 1.0.0 | high | 修复低于引入",
		"worst     | 说不清",
		"stale     | -1",
		"stale     | 说不清",
		"mirror    | 华东镜像 | -1",
		"mirror    | 华东镜像 | 说不清",
		"waiver    | W-01 | A-01 | acme/httpx | 说不清 | 张磊 | 理由",
		"generated | 说不清",
	}
	for _, line := range bad {
		if _, err := Read("t", head+line+"\n"); err == nil {
			t.Fatalf("这一行本该读不成：%q", line)
		} else if got := errs.CodeOf(err); got != errs.CodeParse {
			t.Fatalf("%q：失败代码是 %s，应当是 %s", line, got, errs.CodeParse)
		}
	}
}

func TestStampReadsAnInstantWithItsOffset(t *testing.T) {
	when, err := Stamp("2026-08-17 09:00:00 +08:00")
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if got := when.Format(StampLayout); got != "2026-08-17 09:00:00 +08:00" {
		t.Fatalf("读回来是 %q", got)
	}
	if !when.Equal(time.Date(2026, 8, 17, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("+08:00 的 09:00 应当就是 UTC 的 01:00，却是 %s", when.UTC())
	}
	if _, err := Stamp("说不清"); err == nil {
		t.Fatalf("读不懂的时刻竟然读成了")
	}
}
