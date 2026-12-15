package winservice

import "errors"

// ErrElevationCancelled reports that the user dismissed the UAC prompt.
var ErrElevationCancelled = errors.New("elevation cancelled")
