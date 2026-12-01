package main

import (
	"fmt"
	"math"
	"time"
)

// ---------- 农历 / 节气数据表（与 Worker 版同源，2026-2030 年已对过 lunar-javascript） ----------

var lunarInfo = []int{
	0x04bd8, 0x04ae0, 0x0a570, 0x054d5, 0x0d260, 0x0d950, 0x16554, 0x056a0, 0x09ad0, 0x055d2,
	0x04ae0, 0x0a5b6, 0x0a4d0, 0x0d250, 0x1d255, 0x0b540, 0x0d6a0, 0x0ada2, 0x095b0, 0x14977,
	0x04970, 0x0a4b0, 0x0b4b5, 0x06a50, 0x06d40, 0x1ab54, 0x02b60, 0x09570, 0x052f2, 0x04970,
	0x06566, 0x0d4a0, 0x0ea50, 0x06e95, 0x05ad0, 0x02b60, 0x186e3, 0x092e0, 0x1c8d7, 0x0c950,
	0x0d4a0, 0x1d8a6, 0x0b550, 0x056a0, 0x1a5b4, 0x025d0, 0x092d0, 0x0d2b2, 0x0a950, 0x0b557,
	0x06ca0, 0x0b550, 0x15355, 0x04da0, 0x0a5d0, 0x14573, 0x052d0, 0x0a9a8, 0x0e950, 0x06aa0,
	0x0aea6, 0x0ab50, 0x04b60, 0x0aae4, 0x0a570, 0x05260, 0x0f263, 0x0d950, 0x05b57, 0x056a0,
	0x096d0, 0x04dd5, 0x04ad0, 0x0a4d0, 0x0d4d4, 0x0d250, 0x0d558, 0x0b540, 0x0b5a0, 0x195a6,
	0x095b0, 0x049b0, 0x0a974, 0x0a4b0, 0x0b27a, 0x06a50, 0x06d40, 0x0af46, 0x0ab60, 0x09570,
	0x04af5, 0x04970, 0x064b0, 0x074a3, 0x0ea50, 0x06b58, 0x055c0, 0x0ab60, 0x096d5, 0x092e0,
	0x0c960, 0x0d954, 0x0d4a0, 0x0da50, 0x07552, 0x056a0, 0x0abb7, 0x025d0, 0x092d0, 0x0cab5,
	0x0a950, 0x0b4a0, 0x0baa4, 0x0ad50, 0x055d9, 0x04ba0, 0x0a5b0, 0x15176, 0x052b0, 0x0a930,
	0x07954, 0x06aa0, 0x0ad50, 0x05b52, 0x04b60, 0x0a6e6, 0x0a4e0, 0x0d260, 0x0ea65, 0x0d530,
	0x05aa0, 0x076a3, 0x096d0, 0x04bd7, 0x04ad0, 0x0a4d0, 0x1d0b6, 0x0d250, 0x0d520, 0x0dd45,
	0x0b5a0, 0x056d0, 0x055b2, 0x049b0, 0x0a577, 0x0a4b0, 0x0aa50, 0x1b255, 0x06d20, 0x0ada0,
}

var stermInfo = []int{
	0, 21208, 42467, 63836, 85337, 107014, 128867, 150921, 173149, 195551, 218072, 240693, 263343, 285989, 308563, 331033, 353350, 375494, 397447, 419210, 440795, 462224, 483532, 504758,
}

var solarTerms = []string{
	"小寒", "大寒", "立春", "雨水", "惊蛰", "春分", "清明", "谷雨", "立夏", "小满", "芒种", "夏至", "小暑", "大暑", "立秋", "处暑", "白露", "秋分", "寒露", "霜降", "立冬", "小雪", "大雪", "冬至",
}

var festivalIntros = map[string][2]string{
	"七夕":  {"festival", "七夕是中国的情人节，牛郎织女鹊桥相会。适合表白、约会；注意出行安全。"},
	"万圣节": {"festival", "万圣节是西方的鬼节，南瓜灯、化装舞会。带孩子参加活动注意安全。"},
	"中秋":  {"festival", "中秋节是团圆的日子，赏月、吃月饼。记得和家人团聚；注意月饼别贪多，健康饮食。"},
	"儿童节": {"festival", "儿童节是孩子们的节日，陪孩子玩耍、送礼物。注意孩子安全。"},
	"元宵":  {"festival", "元宵节是春节的尾声，赏花灯、吃汤圆、猜灯谜。注意出行安全，照顾好孩子。"},
	"元旦":  {"festival", "元旦是新年的第一天，辞旧迎新。适合制定新年计划；注意出行安全。"},
	"冬至":  {"term", "冬至是白天最短的一天，也是团圆的日子。北方吃饺子、南方吃汤圆；注意保暖，多吃温补食物。"},
	"劳动节": {"festival", "劳动节是劳动者的节日，适合出游、休息。注意出行安全，错峰出游。"},
	"国庆节": {"festival", "国庆节是祖国的生日，举国欢庆。适合出游；注意出行安全。"},
	"圣诞节": {"festival", "圣诞节是西方的节日，圣诞树、互赠礼物。注意保暖，享受节日气氛。"},
	"处暑":  {"term", "处暑意味着暑气渐退，秋意渐浓。民间有吃鸭子、放河灯的习俗；注意昼夜温差，防感冒。"},
	"夏至":  {"term", "夏至是白天最长的一天。民间有吃凉面、祭神的习俗；注意防暑降温，多补水。"},
	"大寒":  {"term", "大寒是一年中最冷的时候。民间有吃糯米饭、尾牙祭的习俗；注意防寒保暖，迎接春节。"},
	"大暑":  {"term", "大暑是一年中最热的时候。民间有喝伏茶、吃仙草的习俗；注意防暑降温，避免中暑。"},
	"大雪":  {"term", "大雪是降雪增多的日子。民间有吃红薯、喝羊肉汤的习俗；注意防寒保暖，防滑防冻。"},
	"妇女节": {"festival", "妇女节是庆祝女性的日子，记得给妈妈、爱人送上祝福。"},
	"寒露":  {"term", "寒露是寒气渐重的日子。民间有吃芝麻、赏菊的习俗；注意保暖，防寒防燥。"},
	"小寒":  {"term", "小寒是寒冷的开始，腊八前后。民间有吃腊八粥的习俗；注意防寒保暖，防冻防滑。"},
	"小暑":  {"term", "小暑意味着盛夏来临，天气渐热。民间有吃藕、晒伏姜的习俗；注意防暑，饮食清淡。"},
	"小满":  {"term", "小满是麦粒渐满的日子。民间有吃苦菜、祭车神的习俗；注意防暑祛湿。"},
	"小雪":  {"term", "小雪是初雪将至的日子，气温下降。民间有吃糍粑、晒鱼干的习俗；注意保暖，防寒防燥。"},
	"建军节": {"festival", "建军节是纪念中国人民解放军的日子，向军人致敬。"},
	"情人节": {"festival", "情人节是表达爱意的日子，送花、约会。记得给爱人准备惊喜。"},
	"惊蛰":  {"term", "惊蛰是春雷始鸣、万物复苏的日子。民间有“打小人”、吃梨的习俗；注意保暖，预防春寒。"},
	"教师节": {"festival", "教师节是感谢老师的日子，记得给老师送上祝福。"},
	"春分":  {"term", "春分昼夜平分，春天过半。民间有竖蛋、吃春菜的习俗；注意添减衣物，防春困。"},
	"春节":  {"festival", "春节是中国最重要的传统节日，辞旧迎新、阖家团圆。记得给家人拜年，红包压岁；注意燃放烟花安全。"},
	"清明":  {"term", "清明是祭祖扫墓的日子，也是踏青的好时节。注意文明祭扫，防火安全。"},
	"白露":  {"term", "白露是夜凉露重的日子。民间有吃龙眼、喝白露茶的习俗；注意保暖，预防呼吸道疾病。"},
	"秋分":  {"term", "秋分昼夜平分，秋天过半。民间有竖蛋、吃秋菜的习俗；注意添衣，防秋燥。"},
	"立冬":  {"term", "立冬是冬季的开始。民间讲究“立冬补冬”，吃饺子、炖羊肉；天气转冷，注意添衣保暖。"},
	"立夏":  {"term", "立夏是夏季的开始。民间有吃立夏蛋、称人的习俗；注意防暑，饮食清淡。"},
	"立春":  {"term", "立春是二十四节气之首，春天的开始。民间有“咬春”的习俗，吃春饼、春卷；注意保暖，乍暖还寒。"},
	"立秋":  {"term", "立秋是秋季的开始，但暑热未消。民间有“贴秋膘”、吃西瓜的习俗；注意防秋燥，早晚添衣。"},
	"端午":  {"festival", "端午节纪念屈原，吃粽子、赛龙舟、挂艾草。注意饮食卫生，防蚊防暑。"},
	"腊八":  {"festival", "腊八节是腊月的开始，喝腊八粥、腌腊八蒜。注意保暖，迎接春节。"},
	"芒种":  {"term", "芒种是播种与收割的农忙时节。民间有送花神、煮梅的习俗；注意防暑防晒。"},
	"谷雨":  {"term", "谷雨是播种的好时节，雨水滋润谷物。民间有“走谷雨”、喝谷雨茶的习俗；注意防潮防霉。"},
	"重阳":  {"festival", "重阳节又称敬老节，登高、赏菊、插茱萸。记得看望老人；登高注意安全。"},
	"除夕":  {"festival", "除夕是辞旧迎新的日子，吃年夜饭、守岁、贴春联。记得和家人团圆；燃放烟花注意安全。"},
	"雨水":  {"term", "雨水意味着降雨增多，气温回升。民间有“拉保保”、吃龙须面的习俗；注意防寒防湿。"},
	"霜降":  {"term", "霜降是秋季的最后一个节气，初霜出现。民间有吃柿子、赏菊的习俗；注意保暖，防寒防燥。"},
}

var fixedFestivals = map[string]string{
	"1-1":   "元旦",
	"10-1":  "国庆节",
	"10-31": "万圣节",
	"12-25": "圣诞节",
	"2-14":  "情人节",
	"3-8":   "妇女节",
	"5-1":   "劳动节",
	"6-1":   "儿童节",
	"8-1":   "建军节",
	"9-10":  "教师节",
}

var lunarFestivals = [][3]interface{}{
	{12, 8, "腊八"},
	{1, 1, "春节"},
	{1, 15, "元宵"},
	{5, 5, "端午"},
	{7, 7, "七夕"},
	{8, 15, "中秋"},
	{9, 9, "重阳"},
}

func lYearDays(y int) int {
	s := 348
	info := lunarInfo[y-1900]
	i := 0x8000
	for i > 0x8 {
		if info&i != 0 {
			s++
		}
		i >>= 1
	}
	return s + leapDays(y)
}

func leapMonth(y int) int { return lunarInfo[y-1900] & 0xf }

func leapDays(y int) int {
	if leapMonth(y) != 0 {
		if lunarInfo[y-1900]&0x10000 != 0 {
			return 30
		}
		return 29
	}
	return 0
}

func monthDays(y, m int) int {
	if lunarInfo[y-1900]&(0x10000>>uint(m)) != 0 {
		return 30
	}
	return 29
}

var lunarBase = time.Date(1900, 1, 31, 0, 0, 0, 0, time.UTC)

func lunarToSolar(y, m, d int, isLeap bool) time.Time {
	offset := 0
	for yy := 1900; yy < y; yy++ {
		offset += lYearDays(yy)
	}
	leap := leapMonth(y)
	for mm := 1; mm < m; mm++ {
		offset += monthDays(y, mm)
		if leap == mm {
			offset += leapDays(y)
		}
	}
	if isLeap {
		offset += monthDays(y, m)
	}
	offset += d - 1
	return lunarBase.AddDate(0, 0, offset)
}

// lunarYearlyFireDay：公历日期 d 是否是农历月日 (lm, ld) 当年的公历对应日。
// 是则返回该年实际触发的农历日（多半等于 ld）与 true。
// 规则：闰月不触发，只按正月算；当月无此日时（如腊月无三十、某月无三十日）
// 提前到当月最后一天触发，不跳过、不顺延到下月初一。
func lunarYearlyFireDay(lm, ld int, d time.Time) (int, bool) {
	for _, ly := range []int{d.Year() - 1, d.Year(), d.Year() + 1} {
		if ly < 1900 || ly > 2049 {
			continue
		}
		day := ld
		if day > monthDays(ly, lm) {
			day = monthDays(ly, lm)
		}
		if lunarToSolar(ly, lm, day, false).Equal(dateOnly(d)) {
			return day, true
		}
	}
	return 0, false
}

func lunarYearlyMatches(lm, ld int, d time.Time) bool {
	_, ok := lunarYearlyFireDay(lm, ld, d)
	return ok
}

var lunarMonthCN = []string{"", "正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}
var lunarDayCN = []string{
	"", "初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
	"十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
	"廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
}

// lunarDateCN：农历月日中文写法，如农历腊月三十、农历正月初一。
func lunarDateCN(m, d int) string {
	if m < 1 || m > 12 || d < 1 || d > 30 {
		return ""
	}
	return "农历" + lunarMonthCN[m] + "月" + lunarDayCN[d]
}

func sunLongitude(ms float64) float64 {
	jd := ms/86400000 + 2440587.5
	t := (jd - 2451545.0) / 36525
	rad := math.Pi / 180
	l0 := 280.46646 + 36000.76983*t + 0.0003032*t*t
	m := 357.52911 + 35999.05029*t - 0.0001537*t*t
	c := (1.914602-0.004817*t-0.000014*t*t)*math.Sin(m*rad) +
		(0.019993-0.000101*t)*math.Sin(2*m*rad) +
		0.000289*math.Sin(3*m*rad)
	lam := l0 + c - 0.00569 - 0.00478*math.Sin((125.04-1934.136*t)*rad)
	return math.Mod(math.Mod(lam, 360)+360, 360)
}

const termBaseMs = -2208549300000.0 // Date.UTC(1900,0,6,2,5)

func solarTermDate(y, n int) time.Time {
	target := float64((285 + n*15) % 360)
	approx := termBaseMs + 31556925974.7*float64(y-1900) + float64(stermInfo[n])*60000
	lo := approx - 2*86400000
	hi := approx + 2*86400000
	diff := func(ms float64) float64 {
		dd := sunLongitude(ms) - target
		return math.Mod(dd+540, 360) - 180
	}
	for i := 0; i < 60; i++ {
		mid := (lo + hi) / 2
		if diff(mid) < 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	momentMs := (lo + hi) / 2
	bj := time.UnixMilli(int64(momentMs + 8*3600*1000)).UTC()
	return time.Date(bj.Year(), bj.Month(), bj.Day(), 0, 0, 0, 0, time.UTC)
}

func lunarFestivalDates(ly int) map[int64]string {
	out := map[int64]string{}
	for _, f := range lunarFestivals {
		out[lunarToSolar(ly, f[0].(int), f[1].(int), false).UnixMilli()] = f[2].(string)
	}
	// 除夕：农历 12 月最后一天
	out[lunarToSolar(ly, 12, monthDays(ly, 12), false).UnixMilli()] = "除夕"
	return out
}

type festival struct {
	name  string
	kind  string
	intro string
}

func festivalsOn(d time.Time) []festival {
	out := []festival{}
	if name, ok := fixedFestivals[fmt.Sprintf("%d-%d", int(d.Month()), d.Day())]; ok {
		kv := festivalIntros[name]
		out = append(out, festival{name, kv[0], kv[1]})
	}
	for _, ly := range []int{d.Year() - 1, d.Year(), d.Year() + 1} {
		if ly < 1900 || ly > 2049 {
			continue
		}
		for ms, lname := range lunarFestivalDates(ly) {
			if ms == d.UnixMilli() {
				kv := festivalIntros[lname]
				out = append(out, festival{lname, kv[0], kv[1]})
			}
		}
	}
	for n := 0; n < 24; n++ {
		if solarTermDate(d.Year(), n).UnixMilli() == d.UnixMilli() {
			tname := solarTerms[n]
			kv := festivalIntros[tname]
			out = append(out, festival{tname, kv[0], kv[1]})
		}
	}
	return out
}
