// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react'

import kgBadge from '../../../static/kg-badge.png'

import './focalboard_logo.scss'

export default function FocalboardLogoIcon(): JSX.Element {
    return (
        <img
            className='FocalboardLogoIcon Icon'
            src={kgBadge}
            alt='K-Garden Boards'
        />
    )
}
