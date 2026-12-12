package tinvest_test

import (
	"context"
	"fmt"
	"os"
	"time"

	"tinvest"
)

func ExampleClient_GetOperations() {
	client, err := tinvest.NewClient(os.Getenv("TINVEST_TOKEN"))
	if err != nil {
		fmt.Println(err)
		return
	}

	to := time.Now().UTC()
	from := to.AddDate(0, -1, 0)
	types := append(tinvest.TradeTypes(), tinvest.BrokerFeeTypes()...)
	operations, err := client.GetOperations(context.Background(), os.Getenv("TINVEST_ACCOUNT_ID"), from, to, types...)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, operation := range operations {
		fmt.Println(operation.Date, operation.Type, operation.Payment)
	}
}
