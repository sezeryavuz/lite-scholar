// SPDX-License-Identifier: Apache-2.0
//go:build !linux

package main

func privateLimits() error        { return privateErr }
func dropPrivileges(string) error { return privateErr }
func confinePrivate() error       { return privateErr }
