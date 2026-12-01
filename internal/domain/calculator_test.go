package domain

import "testing"

func TestCalculateProductRowStatusesAndSupply(t *testing.T) {
	clusters := []string{"Москва"}

	// 1. OUT_OF_STOCK: пустой FBO, пустой FBS, есть спрос
	out := CalculateProductRow(
		"OFFER-OUT", "Товар 1", 0,
		map[string]int{"Москва": 0},
		map[string]float64{"Москва": 2.0},
		map[string]float64{"Москва": 56.0},
		clusters, 25,
	)
	if out.OverallStatus != StatusOutOfStock || out.Priority != 1 {
		t.Errorf("ожидался статус %s (приоритет 1), получено %s (%d)", StatusOutOfStock, out.OverallStatus, out.Priority)
	}
	// target = 2.0 * 25 = 50: без страхового запаса, ровно на 25 дней.
	if out.TotalSupply != 50 {
		t.Errorf("ожидалась поставка 50, получено %d", out.TotalSupply)
	}

	// 2. NEEDS_FBO: есть остаток FBS, но дефицит на FBO
	needsFBO := CalculateProductRow(
		"OFFER-FBO", "Товар 2", 10,
		map[string]int{"Москва": 10},
		map[string]float64{"Москва": 1.0},
		map[string]float64{"Москва": 28.0},
		clusters, 25,
	)
	if needsFBO.OverallStatus != StatusNeedsFBO || needsFBO.Priority != 2 {
		t.Errorf("ожидался статус %s (приоритет 2), получено %s (%d)", StatusNeedsFBO, needsFBO.OverallStatus, needsFBO.Priority)
	}
	if needsFBO.TotalSupply != 15 {
		t.Errorf("ожидалась поставка 15, получено %d", needsFBO.TotalSupply)
	}

	// 3. NEEDS_FBS: на FBO достаточно, но FBS == 0
	needsFBS := CalculateProductRow(
		"OFFER-FBS", "Товар 3", 0,
		map[string]int{"Москва": 50},
		map[string]float64{"Москва": 1.0},
		map[string]float64{"Москва": 28.0},
		clusters, 25,
	)
	if needsFBS.OverallStatus != StatusNeedsFBS || needsFBS.Priority != 3 {
		t.Errorf("ожидался статус %s (приоритет 3), получено %s (%d)", StatusNeedsFBS, needsFBS.OverallStatus, needsFBS.Priority)
	}
	if needsFBS.TotalSupply != 0 {
		t.Errorf("ожидалась поставка 0, получено %d", needsFBS.TotalSupply)
	}

	// 4. OK: запаса достаточно и на FBO, и на FBS
	okRow := CalculateProductRow(
		"OFFER-OK", "Товар 4", 5,
		map[string]int{"Москва": 50},
		map[string]float64{"Москва": 1.0},
		map[string]float64{"Москва": 28.0},
		clusters, 25,
	)
	if okRow.OverallStatus != StatusOK || okRow.Priority != 4 {
		t.Errorf("ожидался статус %s (приоритет 4), получено %s (%d)", StatusOK, okRow.OverallStatus, okRow.Priority)
	}
}

// TestCalculateProductRowRounding проверяет математическое округление поставки:
// дробная часть меньше 0.5 уходит вниз, 0.5 и больше — вверх.
func TestCalculateProductRowRounding(t *testing.T) {
	clusters := []string{"Москва"}
	// 30 дней продаж, 25 дней запаса: целевой запас = продажи × 25/30.
	const targetDays = 25

	cases := []struct {
		name        string
		periodSales float64
		stock       int
		wantSupply  int
	}{
		// 1 продажа за 30 дней: 25/30 = 0.833 → 1.
		{"1 продажа за 30 дней", 1, 0, 1},
		// 2 продажи за 30 дней: 50/30 = 1.667 → 2.
		{"2 продажи за 30 дней", 2, 0, 2},
		// 14 продаж за 30 дней: 350/30 = 11.667 → 12.
		{"14 продаж за 30 дней", 14, 0, 12},
		// 15 продаж за 30 дней: 375/30 = 12.5 → 13 (половина вверх).
		{"15 продаж за 30 дней", 15, 0, 13},
		// 20 продаж за 30 дней: 500/30 = 16.667 → 17.
		{"20 продаж за 30 дней", 20, 0, 17},
		// 28 продаж за 30 дней: 23.333 − 23 = 0.333 → 0, поставки нет.
		{"дефицит 0.333 округляется в 0", 28, 23, 0},
		// Остаток закрывает целевой запас: дефицит отрицательный.
		{"остаток больше целевого запаса", 1, 1, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := CalculateProductRow(
				"OFFER", "Товар", 10,
				map[string]int{"Москва": tc.stock},
				map[string]float64{"Москва": tc.periodSales / 30},
				map[string]float64{"Москва": tc.periodSales},
				clusters, targetDays,
			)
			if row.TotalSupply != tc.wantSupply {
				t.Errorf("ожидалась поставка %d, получено %d", tc.wantSupply, row.TotalSupply)
			}
			// Нулевая поставка не должна давать статус NEEDS_FBO.
			if tc.wantSupply == 0 && row.OverallStatus == StatusNeedsFBO {
				t.Errorf("поставка 0, но статус %s", row.OverallStatus)
			}
		})
	}
}
