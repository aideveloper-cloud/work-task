// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"fmt"

	"github.com/mattermost/focalboard/server/model"
	"github.com/mattermost/focalboard/server/utils"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

// K-Garden Boards approval workflow.
//
// A division board may designate a supervisor (the "approver") who is the only
// user allowed to change the value of that board's approval property
// ("การอนุมัติ": รออนุมัติ / อนุมัติแล้ว / ตีกลับ). The approver and the approval
// property id are stored on the board's generic Properties map:
//
//	board.Properties["kgApproverUserId"]     -> userID of the division supervisor
//	board.Properties["kgApprovalPropertyId"] -> id of the "การอนุมัติ" select property
//
// checkApprovalPermission enforces this rule server-side, so the restriction
// cannot be bypassed by editing in the browser. It returns a permission error
// (translated to HTTP 403 by the API layer) when a non-approver attempts to
// change the approval value, and nil otherwise.
func (a *App) checkApprovalPermission(oldBlock *model.Block, patch *model.BlockPatch, board *model.Board, modifiedByID string) error {
	if oldBlock == nil || patch == nil || board == nil || board.Properties == nil {
		return nil
	}
	if oldBlock.Type != model.TypeCard {
		return nil
	}

	approvalPropID, _ := board.Properties["kgApprovalPropertyId"].(string)
	approverUserID, _ := board.Properties["kgApproverUserId"].(string)
	if approvalPropID == "" || approverUserID == "" {
		// Board has no approval workflow configured; nothing to enforce.
		return nil
	}

	newPropsRaw, ok := patch.UpdatedFields["properties"]
	if !ok {
		return nil
	}
	newProps, ok := newPropsRaw.(map[string]interface{})
	if !ok {
		return nil
	}
	newVal, _ := newProps[approvalPropID].(string)

	oldVal := ""
	if oldBlock.Fields != nil {
		if oldProps, ok := oldBlock.Fields["properties"].(map[string]interface{}); ok {
			oldVal, _ = oldProps[approvalPropID].(string)
		}
	}

	if newVal == oldVal {
		// Approval value is unchanged by this patch.
		return nil
	}

	if modifiedByID != approverUserID {
		return model.NewErrPermission("เฉพาะผู้อนุมัติของแผนกนี้เท่านั้นที่เปลี่ยนสถานะการอนุมัติได้")
	}

	return nil
}

func cardPropString(block *model.Block, propID string) string {
	if block == nil || block.Fields == nil {
		return ""
	}
	if props, ok := block.Fields["properties"].(map[string]interface{}); ok {
		s, _ := props[propID].(string)
		return s
	}
	return ""
}

// approvalOptionLabel resolves a select option id to its human label (e.g. "อนุมัติแล้ว").
func (a *App) approvalOptionLabel(board *model.Board, propID, optionID string) string {
	for _, p := range board.CardProperties {
		if id, _ := p["id"].(string); id != propID {
			continue
		}
		rawOpts, ok := p["options"].([]interface{})
		if !ok {
			return ""
		}
		for _, o := range rawOpts {
			om, ok := o.(map[string]interface{})
			if !ok {
				continue
			}
			if oid, _ := om["id"].(string); oid == optionID {
				v, _ := om["value"].(string)
				return v
			}
		}
	}
	return ""
}

// notifyApprovalChange reacts to an approval-status change on a card: it records
// an in-app comment on the card and emails the task creator via Gmail. Safe to
// call from the async block-change queue; it is a no-op unless the approval value
// actually changed. Email is skipped when Google is not connected.
func (a *App) notifyApprovalChange(oldBlock, newBlock *model.Block, board *model.Board, modifiedByID string) {
	if oldBlock == nil || newBlock == nil || board == nil || board.Properties == nil || newBlock.Type != model.TypeCard {
		return
	}
	approvalPropID, _ := board.Properties["kgApprovalPropertyId"].(string)
	if approvalPropID == "" {
		return
	}
	newVal := cardPropString(newBlock, approvalPropID)
	if newVal == "" || newVal == cardPropString(oldBlock, approvalPropID) {
		return
	}
	label := a.approvalOptionLabel(board, approvalPropID, newVal)
	if label == "" {
		return
	}

	approverName := modifiedByID
	if u, err := a.GetUser(modifiedByID); err == nil && u != nil {
		approverName = u.Username
	}
	title := newBlock.Title
	if title == "" {
		title = "(ไม่มีชื่อ)"
	}

	// 1) In-app record: a comment on the card.
	now := utils.GetMillis()
	comment := &model.Block{
		ID:        utils.NewID(utils.IDTypeBlock),
		BoardID:   board.ID,
		ParentID:  newBlock.ID,
		Schema:    1,
		Type:      model.TypeComment,
		Title:     fmt.Sprintf("📌 สถานะการอนุมัติ: %s (โดย %s)", label, approverName),
		Fields:    map[string]interface{}{},
		CreatedBy: modifiedByID,
		CreateAt:  now,
		UpdateAt:  now,
	}
	if err := a.InsertBlock(comment, modifiedByID); err != nil {
		a.logger.Error("kg approval: insert comment", mlog.Err(err))
	}

	// 2) Email the task creator via Gmail (no-op if Gmail isn't connected).
	if a.GoogleEnabled() && a.serviceConnected("gmail") {
		if creator, err := a.GetUser(newBlock.CreatedBy); err == nil && creator != nil && creator.Email != "" {
			subject := fmt.Sprintf("[K-Garden Boards] งาน \"%s\" %s", title, label)
			body := fmt.Sprintf("เรียน %s\n\nงาน \"%s\" ในบอร์ด \"%s\"\nสถานะการอนุมัติ: %s\nโดย: %s\n\n— K-Garden Boards",
				creator.Username, title, board.Title, label, approverName)
			if err := a.sendGmail(creator.Email, subject, body); err != nil {
				a.logger.Error("kg approval: send email", mlog.Err(err))
			}
		}
	}
}
