# YAML variableGroups 的 id（#420）

## 结论（已对照官方文档与只读 OpenAPI）

- 官方 [YAML variables](https://help.aliyun.com/zh/yunxiao/user-guide/variables) 写的是 `variableGroups: [<id>, ...]`，用通用变量组数字 id。
- [ListVariableGroups](https://help.aliyun.com/zh/yunxiao/developer-reference/listvariablegroups) / [GetVariableGroup](https://help.aliyun.com/zh/yunxiao/developer-reference/getvariablegroup-get-variable-group) 只返回整数 `id`、`name`、`variables` 等文档字段，**没有**界面新建时的「变量组 ID（默认自动生成）」。
- 实测：把 list/get 的整数 id 或名称写进 YAML 再 `pipeline create`，平台返回 HTTP 400 / `InvalidPipeline.createOrUpdateError` / `1209300`：`variableGroups:["37325","29044"]不存在`。
- 同一套整数 id 对 [AddPipelineRelations](https://help.aliyun.com/zh/yunxiao/developer-reference/addpipelinerelations) / [ListPipelineRelations](https://help.aliyun.com/zh/yunxiao/developer-reference/listpipelinerelations) 是有效的（`refObjectId` 就是这个 id）。已在运行的 YAML 流水线往往 **YAML 里没有 `variableGroups`**，关联走 UI 或 relations API。
- 因此这是平台文档与校验不一致，再加 OpenAPI 未暴露界面「变量组 ID」。CLI **不能**声称已让 YAML `variableGroups` 创建通过校验。

## CLI 能做的

- `flow-variable-groups list` / `get`：help 与成功响应 `meta.yaml_variable_groups` 写明上述限制；`id` 用于 bind，不是目前可被 YAML 接受的引用。加密 `value` 仍是密文。
- `pipeline create` / `update`：若 YAML 含 `variableGroups`，或 `variables` 里有空值键，会在 dry-run / 成功 meta.warnings 里提示；空值会盖住变量组同名密钥。
- 校验失败 `1209300` 且信息含 `variableGroups…不存在` 时，`error.hint` 指向 bind（#421），而不是再试名称或把密文抄进 YAML。

推荐路径：先创建流水线（不要依赖 YAML `variableGroups`），再：

```bash
yunxiao pipeline flow-variable-groups bind --pipeline-id <id> --id <vgId> --yes
```

详见 #421 与 [pipeline-variable-group-relations.md](./pipeline-variable-group-relations.md)（若该文档尚未合入，先看 AddPipelineRelations 官方文档）。
