package shared

// DefaultChannelNo is the only game channel the bundled server exposes.
// Account rows are written from more than one place (robot creation and the
// login repair path); both must agree on this value.
const DefaultChannelNo = "3011"
