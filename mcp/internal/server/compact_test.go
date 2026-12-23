package server

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestCompactActionsSendTheSameEvents(t *testing.T) {
	named := `[{"action":"click","x":40,"y":50,"button":"right","count":2,"modifiers":["ctrl"]},{"action":"move","x":60,"y":70},{"action":"path","points":[[20,20],[80,90]]},{"action":"scroll","x":100,"y":100,"dy":3,"unit":"notch","dx":-1},{"action":"type","text":"hello\nworld"},{"action":"key","keys":["ctrl","a"]},{"action":"key","keys":["right"],"repeat":7},{"action":"hold","keys":["shift","right"],"ms":40},{"action":"hold","keys":["up"],"ms":0},{"action":"pause","ms":0}]`
	compact := `[["click",40,50,"right",2,["ctrl"]],["move",60,70],["path",[[20,20],[80,90]]],["scroll",100,100,3,"notch",-1],["type","hello\nworld"],["key",["ctrl","a"]],["key","right",7],["hold",["shift","right"],40],["hold","up",0],["pause",0]]`
	var inputs [][][]string
	for _, actions := range []string{named, compact} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"window":"0xa1","shot":"s1","capture":"none","actions":` + actions + `}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatal(text(res))
		}
		inputs = append(inputs, e.inputs())
	}
	if !reflect.DeepEqual(inputs[0], inputs[1]) {
		t.Fatalf("named %q, compact %q", inputs[0], inputs[1])
	}
}

func TestInvalidCompactActionsSendNothing(t *testing.T) {
	for _, action := range []string{`[]`, `["missing",10,20]`, `["click",10]`, `["click",null,20]`, `["type",10]`, `["key",[]]`, `["key","right",501]`, `["hold","right"]`, `["hold","right",24001]`, `["hold",[],10]`, `["hold","right",10,2]`, `["move",10,20,30]`, `[10]`, `[null,20]`, `[10,null]`, `[true,20]`, `[10,"twenty"]`, `[10,"20px"]`, `["412"]`, `["click","1e400",20]`, `[10,20,30]`, `[-1,20]`} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"window":"0xa1","shot":"s1","actions":[` + action + `]}`)
		if errorCode(t, res) == "" || get(t, res, "actions.delivery") != "none" || len(e.inputs()) != 0 {
			t.Fatal(action, text(res), e.inputs())
		}
	}
}

func TestClicksWithoutTheirNameSendNamedClickEvents(t *testing.T) {
	var want [][]string
	for _, actions := range []string{`[["click",40,50,"right",2,["ctrl"]]]`, `[[40,50,"right",2,["ctrl"]]]`, `[{"action":"click","x":40,"y":50,"button":"right","count":2,"modifiers":["ctrl"]}]`} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatal(actions, text(res))
		}
		if want == nil {
			want = e.inputs()
		} else if !reflect.DeepEqual(e.inputs(), want) {
			t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
		}
	}
}

func TestInvalidCompactActionsNameTheirForm(t *testing.T) {
	for action, want := range map[string]string{
		`[10,20,"double"]`:                `actions[0].button must be left, right or middle, not "double"; the array is [x,y,button?,count?,modifiers?], such as [10,20] for a left click or [10,20,"left",2] for a double click`,
		`[10,20,0]`:                       `actions[0].button must be left, right or middle, not 0; the array is [x,y,button?,count?,modifiers?]`,
		`[10,20,4]`:                       `actions[0].button must be left, right or middle, not 4`,
		`[10,20,1.5]`:                     `actions[0].button must be left, right or middle, not 1.5`,
		`["path",[[1,1],[5,5]],"line",0]`: `actions[0].button must be left, right, middle or none, not 0; the array is [path,points,curve?,button?,modifiers?]`,
		`{"action":"click","x":10,"y":20,"button":-1}`: `actions[0].button must be left, right or middle, not -1`,
		`[10,20,"left",2,[],7]`:                        `actions[0] has 6 items: a click is [x,y,button?,count?,modifiers?]`,
		`["scroll",10,20,"down"]`:                      `; the array is [scroll,x,y,dy,unit?,dx?]`,
		`["move",10,20,30]`:                            `actions[0] has 4 items, too many for [move,x,y]`,
		`["clik",10,20]`:                               `actions[0][0] is no action: "clik"; an action is one of [x,y,button?,count?,modifiers?], [click,x,y,button?,count?,modifiers?], [move,x,y],`,
		`[true,20]`:                                    `actions[0][0] must be an action name or a click's x, not true; an action is one of`,
		`[]`:                                           `actions[0] is an empty action; an action is one of`,
	} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"window":"0xa1","shot":"s1","actions":[` + action + `]}`)
		if errorCode(t, res) != "invalid_arguments" || !strings.Contains(text(res), want) || len(e.inputs()) != 0 {
			t.Errorf("%s: %s, want %s", action, text(res), want)
		}
	}
}

func TestPixelsScrollsAsPx(t *testing.T) {
	var want [][]string
	for _, actions := range []string{`[["scroll",100,100,40,"px"]]`, `[["scroll",100,100,40,"pixels"]]`, `[{"action":"scroll","x":100,"y":100,"dy":40,"unit":"pixel"}]`} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatal(actions, text(res))
		}
		if want == nil {
			want = e.inputs()
		} else if !reflect.DeepEqual(e.inputs(), want) {
			t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
		}
	}
}

func TestNotchesScrollsAsNotch(t *testing.T) {
	var want [][]string
	for _, actions := range []string{`[["scroll",100,100,3,"notch"]]`, `[["scroll",100,100,3,"notches"]]`, `[["scroll",100,100,3,"wheel"]]`, `[["scroll",100,100,3,"steps"]]`,
		`[["scroll",100,100,3,"clicks"]]`, `[["scroll",100,100,3,"ticks"]]`, `[{"action":"scroll","x":100,"y":100,"dy":3,"unit":"notches"}]`} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatal(actions, text(res))
		}
		if want == nil {
			want = e.inputs()
		} else if !reflect.DeepEqual(e.inputs(), want) {
			t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
		}
	}
}

// Models write buttons as their X11 numbers, 1 left, 2 middle and 3 right, such as [x,y,1,2] for a double click.
func TestButtonNumbersAreTheirNames(t *testing.T) {
	for _, group := range [][]string{
		{`[[40,50,"left",2]]`, `[[40,50,1,2]]`, `[["click",40,50,1,2]]`, `[{"action":"click","x":40,"y":50,"button":1,"count":2}]`},
		{`[[40,50,"middle"]]`, `[[40,50,2]]`, `[{"action":"click","x":40,"y":50,"button":2.0}]`},
		{`[[40,50,"right",1,["ctrl"]]]`, `[[40,50,3,1,["ctrl"]]]`},
		{`[["path",[[20,20],[80,90]],"line","right"]]`, `[["path",[[20,20],[80,90]],"line",3]]`, `[{"action":"path","points":[[20,20],[80,90]],"button":3}]`},
	} {
		var want [][]string
		for _, actions := range group {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200)
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
			if res.IsError || get(t, res, "actions.delivery") != "complete" {
				t.Fatal(actions, text(res))
			}
			if want == nil {
				want = e.inputs()
			} else if !reflect.DeepEqual(e.inputs(), want) {
				t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
			}
		}
	}
}

// Some models send the numbers of act's arrays as strings, such as ["412","88"] for a click.
func TestNumbersGivenAsStringsAreNumbers(t *testing.T) {
	for _, group := range [][]string{
		{`[[40,50,"right",2]]`, `[["40","50","right","2"]]`, `[["click"," 40 ","50.0","3","2"]]`, `[{"action":"click","x":"40","y":"50","button":"right","count":"2"}]`},
		{`[["path",[[20,20],[80,90]]]]`, `[["path",[["20","20"],[80,"90"]]]]`},
		{`[["scroll",100,100,-3,"notch",1]]`, `[["scroll","100","100","-3","notch","1"]]`},
		{`[["key","right",7],["hold","up",40],["pause",10]]`, `[["key","right","7"],["hold","up","40"],["pause","10"]]`, `[{"action":"key","keys":["right"],"repeat":"7"},{"action":"hold_key","text":"up","duration":"0.04"},{"action":"pause","ms":"10"}]`},
	} {
		var want [][]string
		for _, actions := range group {
			e := newTestEnv(t)
			e.window("0xa1", "1a", 320, 200)
			e.screenshot(`{"window":"0xa1"}`)
			res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
			if res.IsError || get(t, res, "actions.delivery") != "complete" {
				t.Fatal(actions, text(res))
			}
			if want == nil {
				want = e.inputs()
			} else if !reflect.DeepEqual(e.inputs(), want) {
				t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
			}
		}
	}
}

func TestPointClicksSendNamedClickEvents(t *testing.T) {
	var want [][]string
	for _, actions := range []string{`[{"action":"click","x":40,"y":50}]`, `[["click",40,50]]`, `[[40,50]]`} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		res := e.act(`{"shot":"s1","capture":"none","actions":` + actions + `}`)
		if res.IsError || get(t, res, "actions.delivery") != "complete" {
			t.Fatal(text(res))
		}
		if want == nil {
			want = e.inputs()
		} else if !reflect.DeepEqual(e.inputs(), want) {
			t.Fatalf("%s sent %v, want %v", actions, e.inputs(), want)
		}
	}
}

// The supplied shot, including a zoom, binds the target even after another
// window was captured. Exercise the registered MCP tool, not only its parser.
func TestShotIdentifiesWindow(t *testing.T) {
	for _, zoom := range []bool{false, true} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.window("0xb2", "2b", 320, 200)
		shot := shotID(t, e.screenshot(`{"window":"0xa1"}`))
		want := [][]string{{"move", "5", "10", "click", "left", "1", "-"}}
		if zoom {
			shot = shotID(t, e.screenshot(`{"window":"0xa1","region":{"shot":"s1","x":40,"y":20,"width":100,"height":50}}`))
			want[0][1], want[0][2] = "25", "20"
		}
		e.screenshot(`{"window":"0xb2"}`)
		session := connect(t, e.server, nil)
		args, _ := json.Marshal(map[string]any{"shot": shot, "capture": "none", "actions": [][]int{{10, 20}}})
		res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "act", Arguments: json.RawMessage(args)})
		if err != nil {
			t.Fatal(err)
		}
		res = mirrored(t, res)
		if res.IsError || get(t, res, "actions.delivery") != "complete" || !reflect.DeepEqual(e.inputs(), want) {
			t.Fatal(text(res), e.inputs())
		}
		for _, run := range readInputLog(t, e.inputLog) {
			if run.Event == "start" && !strings.Contains(strings.Join(run.Argv, " "), "/fake/0xa1.eis") {
				t.Fatalf("input went to another window: %v", run.Argv)
			}
		}
	}
}

func TestShotTargetCannotFallBackToAnotherWindow(t *testing.T) {
	for _, change := range []func(*testEnv){
		func(e *testEnv) { e.server.shots.remove("s1") },
		func(e *testEnv) { e.fake.removeWindow("0xa1") },
		func(e *testEnv) { e.fake.with(func() { e.fake.find("0xa1").StableID = "new" }) },
		func(e *testEnv) { e.fake.with(func() { e.fake.find("0xa1").Width = 400 }) },
	} {
		e := newTestEnv(t)
		e.window("0xa1", "1a", 320, 200)
		e.screenshot(`{"window":"0xa1"}`)
		e.window("0xb2", "2b", 320, 200)
		e.screenshot(`{"window":"0xb2"}`)
		change(e)
		res := e.act(`{"shot":"s1","capture":"none","actions":[[10,20]]}`)
		if errorCode(t, res) == "" || get(t, res, "actions.delivery") != "none" || len(e.inputs()) != 0 {
			t.Fatal(text(res), e.inputs())
		}
	}
}
