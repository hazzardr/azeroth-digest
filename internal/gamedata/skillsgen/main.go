// Command skillsgen writes internal/gamedata/skills.csv: the skill levels of every profession recipe in WoW
// Forever, from the game client's SkillLineAbility table as wago.tools publishes it. The Battle.net API doesn't
// say what skill a recipe needs, but the client does, keyed by the same ID as the API's recipe.
//
// Run it with `mise run gamedata:skills` after a Forever patch.
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strconv"
	"time"
)

const (
	wago = "https://wago.tools"
	// product is wago.tools' name for WoW Forever.
	product = "wowf"
)

// professions are the skill lines kept, as the Battle.net API numbers professions: Blacksmithing,
// Leatherworking, Alchemy, Herbalism, Cooking, Mining, Tailoring, Engineering, Enchanting, Fishing, Skinning and
// First Aid.
var professions = []int{164, 165, 171, 182, 185, 186, 197, 202, 333, 356, 393, 129}

func main() {
	out := flag.String("out", "internal/gamedata/skills.csv", "file to write")
	build := flag.String("build", "", "Forever build, e.g. 1.60.1.70862 (default: wago.tools' latest)")
	flag.Parse()
	if err := run(*out, *build); err != nil {
		log.Fatal(err)
	}
}

func run(out, build string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if build == "" {
		var err error
		if build, err = latestBuild(ctx); err != nil {
			return err
		}
	}
	body, err := get(ctx, wago+"/db2/SkillLineAbility/csv?build="+build)
	if err != nil {
		return err
	}
	defer body.Close()
	rows, err := recipeSkills(body)
	if err != nil {
		return err
	}

	f, err := os.Create(out)
	if err != nil {
		return err
	}
	fmt.Fprintf(f, "# WoW Forever %s SkillLineAbility, from %s. Written by skillsgen; don't edit.\n", build, wago)
	w := csv.NewWriter(f)
	_ = w.Write([]string{"recipe_id", "profession_id", "yellow", "grey"})
	_ = w.WriteAll(rows)
	if err := errors.Join(w.Error(), f.Close()); err != nil {
		return err
	}
	log.Printf("wrote %d recipes from Forever %s to %s", len(rows), build, out)
	return nil
}

func latestBuild(ctx context.Context) (string, error) {
	body, err := get(ctx, wago+"/api/builds")
	if err != nil {
		return "", err
	}
	defer body.Close()
	var builds map[string][]struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(body).Decode(&builds); err != nil {
		return "", fmt.Errorf("builds: %w", err)
	}
	if len(builds[product]) == 0 {
		return "", fmt.Errorf("wago.tools lists no %s builds", product)
	}
	return builds[product][0].Version, nil
}

// recipeSkills keeps the profession rows with skill levels: TrivialSkillLineRankLow is where a recipe turns
// yellow (stops always giving a skill point) and TrivialSkillLineRankHigh where it turns grey (gives none).
func recipeSkills(r io.Reader) ([][]string, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("SkillLineAbility header: %w", err)
	}
	col := map[string]int{}
	for i, name := range header {
		col[name] = i
	}
	for _, name := range []string{"ID", "SkillLine", "TrivialSkillLineRankLow", "TrivialSkillLineRankHigh"} {
		if _, ok := col[name]; !ok {
			return nil, fmt.Errorf("SkillLineAbility has no %s column", name)
		}
	}
	var out [][]string
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("SkillLineAbility: %w", err)
		}
		line, _ := strconv.Atoi(rec[col["SkillLine"]])
		yellow, grey := rec[col["TrivialSkillLineRankLow"]], rec[col["TrivialSkillLineRankHigh"]]
		if !slices.Contains(professions, line) || grey == "0" {
			continue
		}
		out = append(out, []string{rec[col["ID"]], rec[col["SkillLine"]], yellow, grey})
	}
	slices.SortFunc(out, func(a, b []string) int {
		x, _ := strconv.Atoi(a[0])
		y, _ := strconv.Atoi(b[0])
		return x - y
	})
	return out, nil
}

func get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "azeroth-digest skillsgen")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return resp.Body, nil
}
