package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCLIRun(t *testing.T) {
	dir := t.TempDir()
	srcDB := filepath.Join(dir, "stracker.db3")
	hubDB := filepath.Join(dir, "hub.db")

	db, err := sql.Open("sqlite", srcDB)
	if err != nil {
		t.Fatalf("open src db: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE Players (PlayerId INTEGER PRIMARY KEY, SteamGuid TEXT, Name TEXT, ArtInt INTEGER DEFAULT 0);
		CREATE TABLE Tracks (TrackId INTEGER PRIMARY KEY, Track TEXT, UiTrackName TEXT, Length REAL);
		CREATE TABLE Cars (CarId INTEGER PRIMARY KEY, Car TEXT, UiCarName TEXT, Brand TEXT);
		CREATE TABLE Session (SessionId INTEGER PRIMARY KEY, TrackId INTEGER, SessionType TEXT, Multiplayer INTEGER, NumberOfLaps INTEGER, Duration INTEGER, ServerIpPort TEXT, StartTimeDate INTEGER, EndTimeDate INTEGER);
		CREATE TABLE PlayerInSession (PlayerInSessionId INTEGER PRIMARY KEY, SessionId INTEGER, PlayerId INTEGER, CarId INTEGER);
		CREATE TABLE Lap (LapId INTEGER PRIMARY KEY, PlayerInSessionId INTEGER, LapTime INTEGER, SectorTime0 INTEGER, SectorTime1 INTEGER, SectorTime2 INTEGER, Valid INTEGER, Timestamp INTEGER, MaxSpeed_KMH REAL, Cuts INTEGER, GripLevel REAL);
		INSERT INTO Players VALUES (1, '90000008000000001', 'TestDriver', 0);
		INSERT INTO Tracks VALUES (1, 'spa', 'Spa', 7004);
		INSERT INTO Cars VALUES (1, 'ks_ferrari_f2004', 'Ferrari F2004', 'Ferrari');
		INSERT INTO Session VALUES (1, 1, 'Practice', 1, 0, 60, '127.0.0.1:9600', 1733500000, 0);
		INSERT INTO PlayerInSession VALUES (1, 1, 1, 1);
		INSERT INTO Lap VALUES (1, 1, 119000, 32000, 49000, 38000, 1, 1733500100, 310.0, 0, 1.0);
	`)
	db.Close()
	if err != nil {
		t.Fatalf("seed src db: %v", err)
	}

	outFile, err := os.CreateTemp(dir, "stdout-*")
	if err != nil {
		t.Fatalf("create temp stdout: %v", err)
	}
	defer outFile.Close()

	if err := run([]string{"-db", hubDB, "-src", srcDB}, outFile, os.Stderr); err != nil {
		t.Fatalf("run CLI failed: %v", err)
	}

	data, err := os.ReadFile(outFile.Name())
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	if !strings.Contains(string(data), "laps_imported=1 laps_skipped=0") {
		t.Fatalf("unexpected CLI output: %q", string(data))
	}

	if err := run([]string{"-db", hubDB}, outFile, os.Stderr); err == nil {
		t.Fatalf("expected error when -src is missing")
	}
}
