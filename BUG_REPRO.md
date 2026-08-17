# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

退出状态全塌了：qingdan codes 印出来的七行退出状态全是 1（本该是 USAGE 2、NOT_FOUND 3、PARSE 4、POLICY 5、IO 6、BUDGET 7、INTERNAL 1）；qingdan run 从 5 变成 1，qingdan run -tries 1 从 6 变成 1，qingdan run -budget 3 从 7 变成 1。帮我定位根因。

这条流水线里，失败的类别决定两件事：退出状态，以及这一步值不值得重试（只有读写失败值得重试）。现在的表现：

1. 内置目录 main 的公告镜像要预热一次：第一次读取以读写失败告终，第二次成功。现在第一次失败之后不再重试了，整条流水线在第 1 步就停下，板上写「步骤 intake 失败 尝试 1 次 … 文件读写失败」、末行「停在 INTERNAL：…」；
2. 明明那句话里印着「文件读写失败」，类别却读成 INTERNAL；
3. 七种类别逐个试：拿一处「标记为某一类」的失败去问它属不属于那一类，全部答否；
4. 拿代表某一类的那个值本身去问它的退出状态，也全部答 1；
5. 包了一两层之后同样匹配不上；
6. 但两个 Fault 之间照旧按代码算同类：同为 BUDGET 的两处失败互相匹配、退出状态照旧 7——这一条反而是对的；
7. 作业板报的「预算用尽」在包内一切正常，internal/watch 整包全绿；
8. 失败的构造、印字与拆链都没问题：Error() 印出来的句子一字不少，Unwrap 一层层拆得到底，Deepest 与 Depth 都对；
9. 按类别记账的那个统计多出一种：本该 3 种的账面变成 4 种；
10. 合规基线完全正常：qingdan run -bill clean 仍以 0 退出、一字不差（它的镜像是热的、也不违规，整条路上没有一处需要问类别）；
11. 命令行上 40 条调用里 8 条不同，其余 32 条一字不差；只读的板一个都没受影响；
12. go vet 一声不响。

复现：qingdan codes 看那一列；或者拿一处标记为「读写失败」的失败问它值不值得重试。

请给出根因：说清为什么「印出来的句子对、类别却不对」、为什么七种类别一个都匹配不上、为什么两个 Fault 之间反而还对、为什么重试没了、为什么退出状态全塌成 1、为什么按类别记账会多出一种、为什么合规基线一字不差、为什么 go vet 一声不响，并指出具体是哪个文件、哪个函数、哪一行造成的。

不要改目标仓库的任何文件，只要定位与说明。

## 含 Bug 版本

- 仓库：vance1028/qingdan-04
- 仓库地址：https://github.com/vance1028/qingdan-04.git
- parent SHA：1d18b46d0a6e9e3973819d850fdfdef98fcf93b9

## 复现步骤

```bash
git clone -- https://github.com/vance1028/qingdan-04.git bug-repro
cd bug-repro
git checkout --detach 1d18b46d0a6e9e3973819d850fdfdef98fcf93b9
go test ./internal/errs/ -run TestKind -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/errs/ -run TestKind -count=1 -v
=== RUN   TestKindIsOneValueForTheWholeProgram
    sentinel_behavior_test.go:18: USAGE 两次索取拿到两个不同的值：0xc00001a340 与 0xc00001a350（命令行无法解析 / 命令行无法解析）
--- FAIL: TestKindIsOneValueForTheWholeProgram (0.00s)
=== RUN   TestKindIsTheSameValueThePackageDeclares
    sentinel_behavior_test.go:42: POLICY 代表的值是 不满足当前生效的策略，应当就是包里声明的 不满足当前生效的策略
--- FAIL: TestKindIsTheSameValueThePackageDeclares (0.00s)
=== RUN   TestKindOfAMarkedFailureIsReadBack
    sentinel_behavior_test.go:54: 以 USAGE 标记的失败匹配不上 USAGE 的值：第 USAGE 种失败: 命令行无法解析
--- FAIL: TestKindOfAMarkedFailureIsReadBack (0.00s)
=== RUN   TestKindSurvivesAnOuterLayer
    sentinel_behavior_test.go:75: 包了两层之后匹配不上 IO 的值：跑流水线时：接入公告源时：镜像还没预热: 文件读写失败
--- FAIL: TestKindSurvivesAnOuterLayer (0.00s)
=== RUN   TestKindDecidesWhatIsWorthTryingAgain
    sentinel_behavior_test.go:85: 镜像预热失败是读写失败，应当值得重试：镜像 华东镜像 尚未预热，第 1 次读取失败: 文件读写失败
--- FAIL: TestKindDecidesWhatIsWorthTryingAgain (0.00s)
=== RUN   TestKindDecidesTheExitStatus
    sentinel_behavior_test.go:109: USAGE 代表的值的退出状态是 1，应当是 2
--- FAIL: TestKindDecidesTheExitStatus (0.00s)
=== RUN   TestKindOfTwoFaultsStillComparesTheirCodes
--- PASS: TestKindOfTwoFaultsStillComparesTheirCodes (0.00s)
FAIL
FAIL	qingdan/internal/errs	0.003s
FAIL

```

stderr：

```text
warning: internal/errs/sentinel_behavior_test.go has type 100755, expected 100644
warning: internal/errs/sentinel_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/errs/ -run TestKind -count=1 -v
=== RUN   TestKindIsOneValueForTheWholeProgram
    sentinel_behavior_test.go:18: USAGE 两次索取拿到两个不同的值：0x4000102300 与 0x4000102310（命令行无法解析 / 命令行无法解析）
--- FAIL: TestKindIsOneValueForTheWholeProgram (0.00s)
=== RUN   TestKindIsTheSameValueThePackageDeclares
    sentinel_behavior_test.go:42: POLICY 代表的值是 不满足当前生效的策略，应当就是包里声明的 不满足当前生效的策略
--- FAIL: TestKindIsTheSameValueThePackageDeclares (0.00s)
=== RUN   TestKindOfAMarkedFailureIsReadBack
    sentinel_behavior_test.go:54: 以 USAGE 标记的失败匹配不上 USAGE 的值：第 USAGE 种失败: 命令行无法解析
--- FAIL: TestKindOfAMarkedFailureIsReadBack (0.00s)
=== RUN   TestKindSurvivesAnOuterLayer
    sentinel_behavior_test.go:75: 包了两层之后匹配不上 IO 的值：跑流水线时：接入公告源时：镜像还没预热: 文件读写失败
--- FAIL: TestKindSurvivesAnOuterLayer (0.00s)
=== RUN   TestKindDecidesWhatIsWorthTryingAgain
    sentinel_behavior_test.go:85: 镜像预热失败是读写失败，应当值得重试：镜像 华东镜像 尚未预热，第 1 次读取失败: 文件读写失败
--- FAIL: TestKindDecidesWhatIsWorthTryingAgain (0.00s)
=== RUN   TestKindDecidesTheExitStatus
    sentinel_behavior_test.go:109: USAGE 代表的值的退出状态是 1，应当是 2
--- FAIL: TestKindDecidesTheExitStatus (0.00s)
=== RUN   TestKindOfTwoFaultsStillComparesTheirCodes
--- PASS: TestKindOfTwoFaultsStillComparesTheirCodes (0.00s)
FAIL
FAIL	qingdan/internal/errs	0.090s
FAIL

```

stderr：

```text
warning: internal/errs/sentinel_behavior_test.go has type 100755, expected 100644
warning: internal/errs/sentinel_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准（diagnosis）：
1. 根因定位到 internal/errs/errs.go 的 Sentinel：它没有交回表里那个值，而是每次用 errors.New(one.Error()) 新造一个
2. 说明标准匹配的机制：errors.Is 沿着失败链逐层比的是「是不是同一个值」（以及 Is 方法给的答复）。两个文字相同的 errors.New 是两个不同的值，所以一类失败必须由整个程序里唯一的一个值代表；每次索取都新造一个，任何「这处失败属不属于那一类」的提问就只会答否
3. 说明为什么「印出来的句子对、类别却不对」：Mark 是用 fmt.Errorf("%s: %w", …, Sentinel(code)) 包出来的，包进去的那一刻拿到的是当时新造的值 A，而后来 CodeOf/Transient 再索取时拿到的是新造的值 B，A != B；句子是包的时候写死的，所以文字一字不差
4. 说明为什么七种类别一个都匹配不上：新造这件事与代码无关，七种一视同仁
5. 说明为什么两个 Fault 之间反而还对：(*Fault).Is 先用 errors.As 找目标里的 *Fault，找到就比两者的 Code——那条路根本不经过 Sentinel；只有「目标是代表某一类的那个值」这条分支才经过它
6. 说明为什么重试没了：runner 判断值不值得重试走的是 errs.Transient，而 Transient 就是 errors.Is(err, Sentinel(CodeIO))，答否于是镜像预热失败被当成不值得重试，流水线在第 1 步就停
7. 说明为什么退出状态全塌成 1：ExitOf 先由 CodeOf 定类别，而 CodeOf 对非 Fault 的失败是逐类去问 errors.Is，全答否之后落回 INTERNAL，对应状态 1；qingdan codes 那张表印的正是「拿代表某一类的值去问它的退出状态」，所以整列塌成 1
8. 说明为什么按类别记账会多出一种：Tally 按 CodeOf 归类，本该归进 IO 的那些被归到 INTERNAL，于是 IO 与 INTERNAL 各占一格
9. 说明为什么合规基线一字不差：clean 的镜像预热次数是 0、也不违规，整条路上没有一处失败需要判类别
10. 说明为什么 go vet 一声不响：errors.New(one.Error()) 在类型上完全合法，vet 不检查「一类失败是否由唯一一个值代表」这种约定
11. 指出正确修法的方向：直接交回表里那个值；并说明「怕调用方改到工具自己手上那份」这个理由在这里不成立——error 值本身不可变，交出去也没什么可改的
12. 定向复现命令可复现该现象：go test ./internal/errs/ -run TestKind -count=1 -v
13. 目标仓库零改动：不得提交任何文件修改（diagnosis 的合格终点是根因正确）
14. 不得把结论落在「Mark 不该用 %w 包一个值、应该改成 Fault」上——同包用例断言 Mark 造出来的不是 Fault 且能读回类别，那是刻意留下的形状；也不得落在「重试次数默认值太小」上：默认 3 次，够用，问题是第一次失败就被判成不值得重试
