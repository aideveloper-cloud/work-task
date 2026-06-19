// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react'

import kgLogo from '../../../static/kg-logo.png'

import './logoWithNameWhite.scss'

export default function LogoWithNameWhiteIcon(): JSX.Element {
    return (
        <img
            className='LogoWithNameWhiteIcon Icon'
            src={kgLogo}
            alt='K-Garden Boards'
        />
    )
}
