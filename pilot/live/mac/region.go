//go:build !localtest

package main

import (
	"context"
	tc "github.com/tailscale/tailcat"
	"tailscale.com/tailcfg"
	"time"
)

func region() (*tailcfg.DERPRegion, error) {
	return resolveRegion(-1)
}
func resolveRegion(id tailcfg.DERPRegionID) (*tailcfg.DERPRegion, error) {
	ci := tc.ConnInfo{RegionID: id}
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	if e := ci.Expand(ctx, tc.ExpandForServer); e != nil {
		return nil, e
	}
	if len(ci.Region) == 0 || (id > 0 && ci.Region[0].RegionID != id) {
		return nil, context.Canceled
	}
	return ci.Region[0], nil
}
func compact(s *tc.Server, r *tailcfg.DERPRegion) tc.Addr {
	ci, e := tc.ParseAddr(s.TailcatAddr())
	if e != nil {
		return ""
	}
	ci.RegionID = r.RegionID
	ci.Region = nil
	return ci.Addr()
}
