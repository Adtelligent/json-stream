DST ?= test/
SRC ?= /tmp/input.go

runWithAllFlags: clear
	go run ./cmd/json-stream $(FLAGS) -copyFunctionsFeature -requiredFields=$(REQ_FIELDS_CONFIG) -rawStringFields=$(RAW_STRING_FIELDS_CONFIG) -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

runWithAllFlagsAndBoolToInt: clear
	go run ./cmd/json-stream $(FLAGS) -boolToInt -copyFunctionsFeature -requiredFields=$(REQ_FIELDS_CONFIG) -rawStringFields=$(RAW_STRING_FIELDS_CONFIG) -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

runWithCopyFeaturesFlag: clear
	go run ./cmd/json-stream $(FLAGS) -copyFunctionsFeature -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

runWithBoolToIntFlag: clear
	go run ./cmd/json-stream $(FLAGS) -boolToInt -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

runWithFlags: clear
	go run ./cmd/json-stream $(FLAGS) -boolToInt -copyFunctionsFeature -requiredFields=$(REQ_FIELDS_CONFIG) -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

runWithRawStringFields: clear
	go run ./cmd/json-stream $(FLAGS) -rawStringFields=$(RAW_STRING_FIELDS_CONFIG) -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

run: clear
	go run ./cmd/json-stream $(FLAGS) -- $(SRC) $(DST)
	$(GOPATH)/bin/qtc -dir=$(DST)

clear:
	rm -f $(DST)*.gen.go
	rm -f $(DST)*.gen.qtpl.go
	rm -f $(DST)*.gen.qtpl
