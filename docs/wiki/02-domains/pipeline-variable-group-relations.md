# 流水线与变量组关联（#421）

官方 OpenAPI：

- [AddPipelineRelations](https://help.aliyun.com/zh/yunxiao/developer-reference/addpipelinerelations)
- [DeletePipelineRelations](https://help.aliyun.com/zh/yunxiao/developer-reference/deletepipelinerelations)
- 只读核对可用 [ListPipelineRelations](https://help.aliyun.com/zh/yunxiao/developer-reference/listpipelinerelations)（`GET .../pipelines/{id}/pipelineObjRel/VARIABLE_GROUP/list`，返回 `refObjectId`）

## CLI

```bash
yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --dry-run
yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId>[,<vgId>...] --yes
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --dry-run
yunxiao pipeline flow-variable-groups unbind --pipeline-id <id> --id <vgId> --yes
yunxiao pipeline flow-variable-groups get --id <vgId>
```

均为 high-risk-write，需 `--dry-run` 或 `--yes`。`unbind` 一次只解绑一个变量组（与官方 path 参数一致）。`bind` 之后用 `get --id` 看 `relatedPipelines`。

`--id` 使用 `flow-variable-groups list` / `get` 返回的整数 id。该 id 与 ListPipelineRelations 的 `refObjectId` 是同一个值。

## 与 create / copy 的关系

`pipeline create` / `copy` 只提交 YAML，**不会**自动带上变量组关联。`copy` 是 get YAML + create，界面或 OpenAPI 绑定的关联不会跟着走。新流水线必须 `bind`。

YAML `variableGroups` 是另一条创建时内嵌路径，平台目前可能拒绝 list/get 的数字 id 和名称（#420）。私密变量请走变量组关联，不要把加密 value 抄进 YAML `variables`。
