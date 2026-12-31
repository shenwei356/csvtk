package main

// Embed IANA time zone data for Windows builds that run without Go installed.
import _ "time/tzdata"
