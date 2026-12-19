//go:build !windows

package app

import "github.com/egoist/mygo"

func (a *app) claimPlayerInstance() (bool, error) { return mygo.App.RequestSingleInstanceLock(), nil }
