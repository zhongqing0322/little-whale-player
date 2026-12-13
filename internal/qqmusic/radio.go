package qqmusic

import (
	"context"
	"fmt"
)

// PersonalRadio returns one batch from QQ Music's personalized station.
func PersonalRadio(first bool) ([]Track, error) {
	s, err := signedSession()
	if err != nil {
		return nil, err
	}
	const module, method = "music.radioProxy.MbTrackRadioSvr", "get_radio_track"
	firstPlay := 0
	if first {
		firstPlay = 1
	}
	var data object
	param := map[string]any{"id": 99, "firstplay": firstPlay, "num": 15}
	if err := rpcWithSession(context.Background(), s, module, method, param, &data, authenticatedComm(s), nil); err != nil {
		return nil, err
	}
	tracks := convertTracks(objects(data, "tracks"))
	if len(tracks) == 0 {
		return nil, fmt.Errorf("qqmusic: personal station returned no playable entries")
	}
	return tracks, nil
}
