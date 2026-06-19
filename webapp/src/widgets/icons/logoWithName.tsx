// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react'

import kgLogo from '../../../static/kg-logo.png'

import './logoWithName.scss'

export default function LogoWithNameIcon(): JSX.Element {
    return (
        <img
            className='LogoWithNameIcon Icon'
            src={kgLogo}
            alt='K-Garden Boards'
        />
    )
}
