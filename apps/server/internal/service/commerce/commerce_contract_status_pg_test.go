package commerce

import (
	"testing"

	"vogo/internal/model"
)

// 合同改状态的 UPDATE 里同一个参数既写进 varchar 列、又和文本常量比较，PostgreSQL 推不出统一类型，
// 报 inconsistent types deduced for parameter $1，任何状态变化都是 500。草稿提交审核、审核通过要能走通。
func TestContractStatusMovesThroughReviewPostgres(t *testing.T) {
	ctx, _, _, order := commercePaidOrderFixture(t)
	contract, err := Commerce().ContractSave(ctx, &model.CommerceContractSaveInput{OrderId: order, Name: "合同",
		AttachmentUrl: "https://files.example.com/contract.pdf"})
	if err != nil {
		t.Fatal(err)
	}

	for _, status := range []string{"reviewing", "approved"} {
		if _, err = Commerce().ContractStatus(ctx, &model.CommerceContractStatusInput{Id: contract.Id, Status: status, Remark: "巡检"}); err != nil {
			t.Fatalf("合同改成 %s 失败：%v", status, err)
		}
	}
}
