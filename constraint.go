// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Ambient names the context a [Req] tests or a [View] carries.
// [MapContext] changes the context and preserves the focus.
type Ambient interface{}

// Focus names a value observed under an ambient context.
// [Map] changes the focus and preserves the context.
type Focus interface{}

// World names an ambient context interpreted under a preorder.
// The caller supplies the order separately in [code.hybscloud.com/cove/world].
type World interface{}
