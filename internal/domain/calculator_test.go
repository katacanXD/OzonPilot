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
		clusters, 25, 3.0,
	)
	if out.OverallStatus != StatusOutOfStock || out.Priority != 1 {
		t.Errorf("ожидался статус %s (приоритет 1), получено %s (%d)", StatusOutOfStock, out.OverallStatus, out.Priority)
	}
	// target = 2.0 * (25 + 3) = 56
	if out.TotalSupply != 56 {
		t.Errorf("ожидалась поставка 56, получено %d", out.TotalSupply)
	}

	// 2. NEEDS_FBO: есть остаток FBS, но дефицит на FBO
	needsFBO := CalculateProductRow(
		"OFFER-FBO", "Товар 2", 10,
		map[string]int{"Москва": 10},
		map[string]float64{"Москва": 1.0},
		map[string]float64{"Москва": 28.0},
		clusters, 25, 3.0,
	)
	if needsFBO.OverallStatus != StatusNeedsFBO || needsFBO.Priority != 2 {
		t.Errorf("ожидался статус %s (приоритет 2), получено %s (%d)", StatusNeedsFBO, needsFBO.OverallStatus, needsFBO.Priority)
	}
	if needsFBO.TotalSupply != 18 {
		t.Errorf("ожидалась поставка 18, получено %d", needsFBO.TotalSupply)
	}

	// 3. NEEDS_FBS: на FBO достаточно, но FBS == 0
	needsFBS := CalculateProductRow(
		"OFFER-FBS", "Товар 3", 0,
		map[string]int{"Москва": 50},
		map[string]float64{"Москва": 1.0},
		map[string]float64{"Москва": 28.0},
		clusters, 25, 3.0,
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
		clusters, 25, 3.0,
	)
	if okRow.OverallStatus != StatusOK || okRow.Priority != 4 {
		t.Errorf("ожидался статус %s (приоритет 4), получено %s (%d)", StatusOK, okRow.OverallStatus, okRow.Priority)
	}
}

// TestCalculateProductRowRounding проверяет математическое округление поставки:
// дробная часть меньше 0.5 уходит вниз, 0.5 и больше — вверх.
func TestCalculateProductRowRounding(t *testing.T) {
	clusters := []string{"Москва"}
	// 30 дней продаж, 31 день запаса (25 + 3 страховки).
	const targetDays, leadTime = 28, 3.0

	cases := []struct {
		name        string
		periodSales float64
		stock       int
		wantSupply  int
	}{
		// 1 продажа за 30 дней: 31/30 = 1.033 → 1 (ceil давал 2).
		{"1 продажа за 30 дней", 1, 0, 1},
		// 2 продажи за 30 дней: 62/30 = 2.067 → 2 (ceil давал 3).
		{"2 продажи за 30 дней", 2, 0, 2},
		// 14 продаж за 30 дней: 434/30 = 14.467 → 14 (ceil давал 15).
		{"14 продаж за 30 дней", 14, 0, 14},
		// 15 продаж за 30 дней: 465/30 = 15.5 → 16 (половина вверх).
		{"15 продаж за 30 дней", 15, 0, 16},
		// 20 продаж за 30 дней: 620/30 = 20.667 → 21.
		{"20 продаж за 30 дней", 20, 0, 21},
		// Остаток 1, спрос 1.033 → дефицит 0.033 → 0, поставки нет.
		{"дефицит 0.033 округляется в 0", 1, 1, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := CalculateProductRow(
				"OFFER", "Товар", 10,
				map[string]int{"Москва": tc.stock},
				map[string]float64{"Москва": tc.periodSales / 30},
				map[string]float64{"Москва": tc.periodSales},
				clusters, targetDays, leadTime,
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
