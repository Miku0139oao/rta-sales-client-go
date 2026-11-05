//go:build js && wasm

// rta-browser runs entirely inside a Web Worker. The only network transport is
// the allowlisted same-origin RTA relay; no workbook bytes leave the browser.
package main

import (
	"encoding/json"
	"errors"
	"strings"
	"syscall/js"

	core "github.com/Miku0139oao/rta-sales-client-go/internal/analysiscore"
	"github.com/Miku0139oao/rta-sales-client-go/internal/browserapp"
)

var app *browserapp.App
var call js.Func

func main() {
	call = js.FuncOf(func(_ js.Value, args []js.Value) any {
		method, payload := args[0].String(), args[1].String()
		var data []byte
		if len(args) > 2 && !args[2].IsUndefined() && !args[2].IsNull() {
			data = make([]byte, args[2].Get("byteLength").Int())
			js.CopyBytesToGo(data, args[2])
		}
		executor := js.FuncOf(func(_ js.Value, p []js.Value) any {
			resolve, reject := p[0], p[1]
			go func() {
				defer func() {
					if recover() != nil {
						reject.Invoke(js.Global().Get("Error").New("Browser operation failed"))
					}
				}()
				result, output, err := invoke(method, []byte(payload), data)
				if err != nil {
					reject.Invoke(js.Global().Get("Error").New(err.Error()))
					return
				}
				encoded, err := json.Marshal(result)
				if err != nil {
					reject.Invoke(js.Global().Get("Error").New("Unable to encode result"))
					return
				}
				value := js.Global().Get("Object").New()
				value.Set("json", string(encoded))
				if output != nil {
					bytes := js.Global().Get("Uint8Array").New(len(output))
					js.CopyBytesToJS(bytes, output)
					value.Set("bytes", bytes)
				}
				resolve.Invoke(value)
			}()
			return nil
		})
		promise := js.Global().Get("Promise").New(executor)
		executor.Release()
		return promise
	})
	js.Global().Set("rtaWasmCall", call)
	js.Global().Call("rtaWasmReady")
	select {}
}

func decode[T any](payload []byte) (T, error) {
	var value T
	err := json.Unmarshal(payload, &value)
	return value, err
}
func invoke(method string, payload, data []byte) (any, []byte, error) {
	if method == "Initialize" {
		p, e := decode[struct {
			Origin string `json:"origin"`
		}](payload)
		if e != nil {
			return nil, nil, e
		}
		app = browserapp.NewRelay(p.Origin, func(name string, value any) {
			encoded, e := json.Marshal(value)
			if e == nil {
				js.Global().Call("rtaWasmEvent", name, string(encoded))
			}
		})
		return nil, nil, nil
	}
	if app == nil {
		return nil, nil, errors.New("browser worker is not initialized")
	}
	switch method {
	case "Configure":
		p, e := decode[browserapp.Config](payload)
		if e != nil {
			return nil, nil, e
		}
		return nil, nil, app.Configure(p)
	case "PutFile":
		p, e := decode[struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}](payload)
		if e != nil {
			return nil, nil, e
		}
		return nil, nil, app.PutFile(p.ID, p.Name, data)
	case "ListSalesAnalysisStores":
		p, e := decode[core.ProfileIDRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.StoresWithSimulation(p.ProfileID, p.SimulateStoreCount)
		return result, nil, e
	case "TestProfile":
		p, e := decode[core.TestProfileRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.TestProfile(p.ProfileID)
		return result, nil, e
	case "RunSalesAnalysis":
		p, e := decode[core.SalesAnalysisRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.Run(p, false)
		return result, nil, e
	case "RetrySalesAnalysis":
		result, e := app.Retry()
		return result, nil, e
	case "GetSalesAnalysisItems":
		p, e := decode[core.SalesAnalysisItemsRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.Items(p)
		return result, nil, e
	case "CancelSalesAnalysis", "Cancel":
		p, e := decode[core.OperationRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		app.Cancel(p.OperationID)
		return nil, nil, nil
	case "ClearSalesAnalysis":
		app.ClearReport()
		return nil, nil, nil
	case "ScanWorkbook":
		p, e := decode[core.ScanWorkbookRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.Scan(p)
		return result, nil, e
	case "Analyze":
		p, e := decode[core.AnalyzeRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.Analyze(p)
		return result, nil, e
	case "RetryFailed":
		p, e := decode[core.OperationRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		result, e := app.RetryWorkbook(p.OperationID)
		return result, nil, e
	case "Apply":
		p, e := decode[core.ApplyRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		return app.Apply(p)
	case "BuildSalesAnalysisWorkbook":
		p, e := decode[core.AnalysisWorkbookRequest](payload)
		if e != nil {
			return nil, nil, e
		}
		output, e := core.BuildWorkbook(p)
		return nil, output, e
	}
	return nil, nil, errors.New("unsupported browser operation: " + strings.TrimSpace(method))
}
