package domain

import (
	"math"
)

func CalculateProductRow(
	offerID, name string,
	fbsStock int,
	fboClusters map[string]int,
	clusterSales map[string]float64, // продажи конкретно по каждому кластеру
	periodSales map[string]float64,
	selectedClusters []string,
	targetDays int,
) ProductSupplyRow {
	clusterData := make(map[string]ClusterStockData, len(selectedClusters))
	totalSupply := 0
	totalSales := 0.0
	anyClusterNeedsFBO := false
	allClustersEmpty := true

	for _, cluster := range selectedClusters {
		stockFBO := fboClusters[cluster]
		sales := clusterSales[cluster]
		periodSalesForCluster := periodSales[cluster]
		totalSales += sales

		if stockFBO > 0 {
			allClustersEmpty = false
		}

		// Целевой запас — ровно на targetDays дней спроса кластера. Никакого
		// страхового запаса сверху нет: запас считается по флагу -postavka.
		targetStock := sales * float64(targetDays)

		deficit := targetStock - float64(stockFBO)
		recSupply := 0
		if deficit > 0 {
			// Округление математическое: 0.5 и выше — вверх, меньше 0.5 — вниз.
			// Ceil давал +1 на любой дробной части, из-за чего медленные товары
			// перезаказывались на единицу.
			recSupply = int(math.Round(deficit))
			if recSupply > 0 {
				anyClusterNeedsFBO = true
			}
		}

		totalSupply += recSupply
		clusterData[cluster] = ClusterStockData{
			PeriodSales: periodSalesForCluster,
			DailySales:  sales,
			StockFBO:    stockFBO,
			Supply:      recSupply,
		}
	}

	// Определение статуса
	status := StatusOK
	priority := 4

	switch {
	case allClustersEmpty && fbsStock == 0 && totalSales > 0:
		status = StatusOutOfStock
		priority = 1
	case anyClusterNeedsFBO:
		status = StatusNeedsFBO
		priority = 2
	case fbsStock == 0:
		status = StatusNeedsFBS
		priority = 3
	}

	return ProductSupplyRow{
		OfferID:       offerID,
		Name:          name,
		TotalSales:    totalSales,
		CurrentFBS:    fbsStock,
		ClusterData:   clusterData,
		TotalSupply:   totalSupply,
		OverallStatus: status,
		Priority:      priority,
	}
}
