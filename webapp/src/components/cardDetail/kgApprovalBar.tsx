// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react'

import {Board} from '../../blocks/board'
import {Card} from '../../blocks/card'
import {createCommentBlock} from '../../blocks/commentBlock'
import mutator from '../../mutator'
import {useAppSelector} from '../../store/hooks'
import {getMe} from '../../store/users'
import {IUser} from '../../user'
import Button from '../../widgets/buttons/button'

import './kgApprovalBar.scss'

type Props = {
    board: Board
    card: Card
}

// K-Garden Boards approval action bar. Visible only to the division's designated
// approver (board.properties.kgApproverUserId). Approving / rejecting sets the
// "การอนุมัติ" select property; the server enforces that only the approver may
// do this and then posts a comment + emails the task owner. A reject reason is
// added as a comment here.
const KgApprovalBar = (props: Props): JSX.Element | null => {
    const {board, card} = props
    const me = useAppSelector<IUser | null>(getMe)
    const [reason, setReason] = useState('')
    const [showReject, setShowReject] = useState(false)
    const [busy, setBusy] = useState(false)

    const approverID = board.properties?.kgApproverUserId as string | undefined
    const approvalPropID = board.properties?.kgApprovalPropertyId as string | undefined

    if (!approverID || !approvalPropID || !me || me.id !== approverID) {
        return null
    }

    const prop = board.cardProperties.find((p) => p.id === approvalPropID)
    if (!prop) {
        return null
    }
    const optionID = (value: string) => prop.options.find((o) => o.value === value)?.id

    const current = (card.fields.properties[approvalPropID] || '') as string

    const setApproval = async (value: string) => {
        const optID = optionID(value)
        if (!optID) {
            return
        }
        setBusy(true)
        try {
            await mutator.changePropertyValue(board.id, card, approvalPropID, optID, 'approval')
        } finally {
            setBusy(false)
        }
    }

    const onApprove = () => setApproval('อนุมัติแล้ว')

    const onReject = async () => {
        await setApproval('ตีกลับ')
        const text = reason.trim()
        if (text) {
            const comment = createCommentBlock()
            comment.parentId = card.id
            comment.boardId = card.boardId
            comment.title = 'เหตุผลที่ตีกลับ: ' + text
            mutator.insertBlock(card.boardId, comment, 'add comment')
        }
        setReason('')
        setShowReject(false)
    }

    const currentLabel = prop.options.find((o) => o.id === current)?.value || 'รออนุมัติ'

    return (
        <div className='KgApprovalBar'>
            <div className='kg-appr-head'>
                <span className='kg-appr-title'>{'การอนุมัติของหัวหน้า'}</span>
                <span className='kg-appr-current'>{'สถานะ: ' + currentLabel}</span>
            </div>
            <div className='kg-appr-actions'>
                <Button
                    filled={true}
                    disabled={busy}
                    onClick={onApprove}
                >{'✓ อนุมัติ'}</Button>
                <Button
                    danger={true}
                    disabled={busy}
                    onClick={() => setShowReject((s) => !s)}
                >{'↩ ตีกลับ'}</Button>
            </div>
            {showReject &&
                <div className='kg-appr-reject'>
                    <input
                        className='kg-appr-input'
                        placeholder='เหตุผลที่ตีกลับ (ไม่บังคับ)'
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                    />
                    <Button
                        danger={true}
                        filled={true}
                        disabled={busy}
                        onClick={onReject}
                    >{'ยืนยันตีกลับ'}</Button>
                </div>}
        </div>
    )
}

export default KgApprovalBar
