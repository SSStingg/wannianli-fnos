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

// ---------- 节日 / 节气内容 ----------
// kind：festival=节日，term=节气；emoji 放在推送标题旁；intro 说明；custom 习俗与注意事项。
type festInfo struct {
	kind   string
	emoji  string
	intro  string
	custom string
}

var festivalIntros = map[string]festInfo{
	// 二十四节气
	"立春": {"term", "🌱", "二十四节气之首，春天的开始。东风送暖，大地解冻，万物开始复苏，一年之计在于春。", "咬春吃春饼、春卷，迎春、打春牛；乍暖还寒，注意保暖。"},
	"雨水": {"term", "🌧️", "降雨开始增多，气温逐步回升，春雨贵如油，草木萌动，正是播种的好时节。", "吃龙须面、拉保保；注意防寒防湿，春捂秋冻。"},
	"惊蛰": {"term", "⚡", "春雷始鸣，蛰伏的虫儿惊醒，桃花渐开，春耕自此开始，万物生机勃勃。", "打小人、吃梨、祭白虎；注意保暖，预防春寒。"},
	"春分": {"term", "🌸", "昼夜平分，春天过半，莺飞草长，阳光明媚，正是踏青赏花的好时候。", "竖蛋、吃春菜、放风筝；注意添减衣物，防春困。"},
	"清明": {"term", "🌿", "气清景明，草木吐绿，既是祭祖扫墓的日子，也是踏青郊游的好时节。", "扫墓祭祖、踏青、插柳、吃青团；文明祭扫，注意防火。"},
	"谷雨": {"term", "🌾", "雨生百谷，春雨滋润大地，秧苗初插、作物新种，春播进入尾声。", "走谷雨、喝谷雨茶、祭仓颉、吃香椿；注意防潮防霉。"},
	"立夏": {"term", "🍉", "夏天的开始，蛙鸣蝉噪，樱桃红了，万物进入生长旺季。", "吃立夏蛋、称人、吃五色饭；注意防暑，饮食清淡。"},
	"小满": {"term", "🌾", "麦粒开始饱满，夏熟作物渐熟，雨水渐多，正是农忙将至的时候。", "吃苦菜、祭车神、抢水；注意防暑祛湿。"},
	"芒种": {"term", "🌱", "有芒的作物到了播种时节，收麦种稻，农事最忙，梅子渐黄，雨水连绵。", "送花神、煮梅、安苗；注意防暑防晒。"},
	"夏至": {"term", "☀️", "一年中白天最长的一天，蝉鸣声起，夏天正式进入盛暑。", "吃凉面、吃馄饨、祭神；注意防暑降温，多补水。"},
	"小暑": {"term", "🌡️", "盛夏来临，天气渐热，荷花盛开，暑气初显，伏天将至。", "吃藕、晒伏姜、喝伏羊；注意防暑，饮食清淡。"},
	"大暑": {"term", "🔥", "一年中最热的时候，酷暑难耐，雷雨频繁，万物在烈日下蓬勃生长。", "喝伏茶、吃仙草、晒伏姜；注意防暑降温，避免中暑。"},
	"立秋": {"term", "🍂", "秋天的开始，但暑热未消，梧桐叶落，早晚渐凉，秋意悄然而至。", "贴秋膘、啃秋吃西瓜、晒秋；注意防秋燥，早晚添衣。"},
	"处暑": {"term", "🍂", "暑气渐退，秋意渐浓，秋高气爽，正是收获与出游的好时候。", "吃鸭子、放河灯、开渔节；注意昼夜温差，防感冒。"},
	"白露": {"term", "💧", "夜凉露重，草木结露，是昼夜温差最大的时节，秋意更浓。", "吃龙眼、喝白露茶、收清露；注意保暖，预防呼吸道疾病。"},
	"秋分": {"term", "🍁", "昼夜平分，秋天过半，丹桂飘香，蟹肥菊黄，丰收的季节到了。", "竖蛋、吃秋菜、送秋牛；注意添衣，防秋燥。"},
	"寒露": {"term", "🍁", "寒气渐重，露水转凉，菊花盛开，秋意渐深，冬天已不远。", "吃芝麻、赏菊、吃螃蟹、登高；注意保暖，防寒防燥。"},
	"霜降": {"term", "❄️", "秋季的最后一个节气，初霜出现，枫叶尽染，秋去冬来。", "吃柿子、赏菊、登高、吃牛肉；注意保暖，防寒防燥。"},
	"立冬": {"term", "❄️", "冬天的开始，万物收藏，水始冰、地始冻，秋收冬藏的时节到了。", "立冬补冬，吃饺子、炖羊肉；天气转冷，注意添衣保暖。"},
	"小雪": {"term", "❄️", "初雪将至，气温下降，寒气渐盛，北方已见雪花，南方开始入冬。", "吃糍粑、晒鱼干、腌腊肉；注意保暖，防寒防燥。"},
	"大雪": {"term", "❄️", "降雪增多，天气更冷，大地银装素裹，农事进入冬闲，适合进补。", "腌肉、喝羊肉汤、吃红薯；注意防寒保暖，防滑防冻。"},
	"冬至": {"term", "🥟", "一年中白天最短、黑夜最长的一天，自此阳气渐生，白昼一天天变长。", "北方吃饺子、南方吃汤圆、祭祖；注意保暖，多吃温补食物。"},
	"小寒": {"term", "🥶", "寒冷的开始，数九寒天，腊八前后，滴水成冰，是一年中最冷的时段之一。", "吃腊八粥、吃黄芽菜、探梅；注意防寒保暖，防冻防滑。"},
	"大寒": {"term", "🥶", "一年中最冷的时候，寒潮南下，腊梅飘香，年味渐浓，春节就在眼前。", "吃糯米饭、尾牙祭、除尘、备年货；注意防寒保暖，迎接春节。"},
	// 中国节日
	"元旦":  {"festival", "🎉", "公历新年的第一天，辞旧迎新，新的一年正式开始。", "跨年、看升旗、制定新年计划；注意出行安全。"},
	"春节":  {"festival", "🧧", "中国最重要的传统节日，辞旧迎新、阖家团圆，是一年中最隆重的日子。", "吃年夜饭、贴春联、拜年、发红包；燃放烟花注意安全。"},
	"元宵":  {"festival", "🏮", "正月十五，春节的尾声，花灯璀璨、月圆人团圆。", "赏花灯、吃汤圆、猜灯谜；注意出行安全，照顾好孩子。"},
	"端午":  {"festival", "🐉", "五月初五，纪念屈原，粽香四溢、龙舟竞渡。", "吃粽子、赛龙舟、挂艾草、戴香囊；注意饮食卫生，防蚊防暑。"},
	"七夕":  {"festival", "🌌", "七月初七，牛郎织女鹊桥相会，是中国的情人节。", "表白、约会、看星星；注意出行安全。"},
	"中秋":  {"festival", "🌕", "八月十五，月圆人团圆，是中国人最看重的团圆节日。", "赏月、吃月饼、和家人团聚；月饼别贪多，健康饮食。"},
	"重阳":  {"festival", "🍂", "九月初九，又称敬老节，登高望远、敬老爱老。", "登高、赏菊、插茱萸、看望老人；登高注意安全。"},
	"腊八":  {"festival", "🥣", "腊月初八，喝腊八粥的日子，年味从这一天开始浓起来。", "熬腊八粥、腌腊八蒜；注意保暖，迎接春节。"},
	"除夕":  {"festival", "🧨", "农历腊月最后一天，辞旧迎新的日子，一年中最有年味的夜晚。", "吃年夜饭、守岁、贴春联；燃放烟花注意安全。"},
	"劳动节": {"festival", "🌷", "5月1日，劳动者的节日，向每一位辛勤工作的人致敬。", "出游、休息；注意出行安全，错峰出游。"},
	"儿童节": {"festival", "🎈", "6月1日，孩子们的节日，童心未泯的日子。", "陪孩子玩耍、送礼物；注意孩子安全。"},
	"妇女节": {"festival", "🌸", "3月8日，庆祝女性的节日，向身边的每一位女性致敬。", "送花、送祝福；记得给妈妈、爱人一句感谢。"},
	"青年节": {"festival", "💪", "5月4日，纪念五四运动，致敬青春与奋斗。", "给年轻人送上祝福；保持热血，继续向前。"},
	"建军节": {"festival", "🎖️", "8月1日，纪念中国人民解放军，向军人致敬。", "看望退伍军人、给孩子讲军人的故事。"},
	"教师节": {"festival", "🍎", "9月10日，感谢老师的日子，师恩难忘。", "给老师送上祝福；一句话就够暖心。"},
	"国庆节": {"festival", "🇨🇳", "10月1日，祖国的生日，举国欢庆的日子。", "看升旗、出游、挂国旗；注意出行安全。"},
	// 国际节日
	"情人节":   {"festival", "💝", "2月14日，表达爱意的日子，玫瑰与巧克力是永恒的主题。", "送花、约会、准备惊喜；记得给爱人一个拥抱。"},
	"愚人节":   {"festival", "🤪", "4月1日，西方的民间节日，这一天善意的玩笑不会被生气。", "开开小玩笑、整蛊游戏；玩笑要适度，别伤感情。"},
	"母亲节":   {"festival", "🌷", "5月的第二个星期日，感恩母亲的日子，康乃馨是专属的礼物。", "送康乃馨、陪妈妈吃饭、打个电话；别忘了说声谢谢。"},
	"父亲节":   {"festival", "👔", "6月的第三个星期日，感恩父亲的日子，父爱如山、沉默而深沉。", "陪爸爸吃饭、送份礼物、打个电话；别忘了说声辛苦了。"},
	"万圣节":   {"festival", "🎃", "10月31日，西方的鬼节，南瓜灯点亮，孩子们扮成小鬼讨糖。", "南瓜灯、化装舞会、不给糖就捣蛋；带孩子参加活动注意安全。"},
	"感恩节":   {"festival", "🦃", "11月的第四个星期四，美国的传统节日，感谢生活中的一切美好。", "吃火鸡、南瓜派、和家人团聚；感恩身边的人。"},
	"黑色星期五": {"festival", "🛍️", "感恩节的次日，西方最大的购物狂欢节，折扣低到离谱。", "蹲折扣、抢购、列好清单再下手；理性消费，别冲动。"},
	"平安夜":   {"festival", "🎄", "12月24日，圣诞节前夜，平安、祥和，互道一声平安。", "吃苹果、报佳音、互赠祝福；记得给在乎的人说声平安。"},
	"圣诞节":   {"festival", "🎄", "12月25日，西方的节日，圣诞树、驯鹿与礼物，处处是欢乐的气氛。", "圣诞树、互赠礼物、吃圣诞大餐；注意保暖，享受节日气氛。"},
	"复活节":   {"festival", "🥚", "春分后第一个满月后的星期日，象征重生与希望，彩蛋和兔子是主角。", "找彩蛋、吃巧克力兔、家庭聚会；带孩子玩找彩蛋游戏。"},
}

var fixedFestivals = map[string]string{
	"1-1":   "元旦",
	"10-1":  "国庆节",
	"10-31": "万圣节",
	"12-24": "平安夜",
	"12-25": "圣诞节",
	"2-14":  "情人节",
	"3-8":   "妇女节",
	"4-1":   "愚人节",
	"5-1":   "劳动节",
	"5-4":   "青年节",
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

// easterSunday：复活节（春分后第一个满月后的第一个星期日），Meeus 算法。
func easterSunday(y int) time.Time {
	a := y % 19
	b := y / 100
	c := y % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := ((h + l - 7*m + 114) % 31) + 1
	return time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

// nthWeekdayOfMonth：某月第 n 个 weekday（如 11 月第 4 个星期四 = 感恩节）。
func nthWeekdayOfMonth(y int, m time.Month, wd time.Weekday, n int) time.Time {
	first := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	delta := (int(wd) - int(first.Weekday()) + 7) % 7
	return first.AddDate(0, 0, delta+(n-1)*7)
}

func thanksgiving(y int) time.Time { return nthWeekdayOfMonth(y, time.November, time.Thursday, 4) }
func blackFriday(y int) time.Time  { return thanksgiving(y).AddDate(0, 0, 1) }
func mothersDay(y int) time.Time   { return nthWeekdayOfMonth(y, time.May, time.Sunday, 2) }
func fathersDay(y int) time.Time   { return nthWeekdayOfMonth(y, time.June, time.Sunday, 3) }

type festival struct {
	name   string
	kind   string
	emoji  string
	intro  string
	custom string
}

func festivalsOn(d time.Time) []festival {
	out := []festival{}
	add := func(name string) {
		kv := festivalIntros[name]
		out = append(out, festival{name, kv.kind, kv.emoji, kv.intro, kv.custom})
	}
	if name, ok := fixedFestivals[fmt.Sprintf("%d-%d", int(d.Month()), d.Day())]; ok {
		add(name)
	}
	// 按规则推算的节日：复活节、感恩节、黑色星期五、母亲节、父亲节
	y := d.Year()
	for _, pair := range []struct {
		day  time.Time
		name string
	}{
		{easterSunday(y), "复活节"},
		{thanksgiving(y), "感恩节"},
		{blackFriday(y), "黑色星期五"},
		{mothersDay(y), "母亲节"},
		{fathersDay(y), "父亲节"},
	} {
		if pair.day.UnixMilli() == d.UnixMilli() {
			add(pair.name)
		}
	}
	for _, ly := range []int{d.Year() - 1, d.Year(), d.Year() + 1} {
		if ly < 1900 || ly > 2049 {
			continue
		}
		for ms, lname := range lunarFestivalDates(ly) {
			if ms == d.UnixMilli() {
				add(lname)
			}
		}
	}
	for n := 0; n < 24; n++ {
		if solarTermDate(d.Year(), n).UnixMilli() == d.UnixMilli() {
			add(solarTerms[n])
		}
	}
	return out
}
