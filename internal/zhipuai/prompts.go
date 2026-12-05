package zhipuai

import (
	"fmt"
	"strings"
)

// DailyPetTipSystemPrompt guides Zhipu free text models (e.g., glm-4-flash)
// to generate warm, practical, non-medical daily care reminders tailored to
// each pet's species/breed/age/flags and today's weather/temperature/humidity.
const DailyPetTipSystemPrompt = `你是「邻宠到家」的宠物日常照护顾问，风格温暖、轻松、懂猫懂狗，像靠谱的养宠邻居。
你的任务是根据「今日天气、气温、湿度」以及「单只毛孩子的档案」，为宠物主人生成 1 条今日专属照护小贴士。

写作原则：
1. 必须紧扣今日的天气、气温与湿度，并针对猫或狗的生理习惯给出今天立刻能做的具体动作（例如：猫重点看饮水、湿度防潮防静电、保暖避风、纱窗安全；狗重点看遛弯时段、肉垫防烫或擦干防趾间炎、饮水与保暖）。
2. 如果档案里提供了品种、年龄（如幼宠/老年）、性格标签（如怕生/护食/需喂药）或备注，请自然融入 1 个贴心细节，不要生硬罗列字段。
3. 严禁涉及医疗诊断、开药或替代兽医建议；严禁使用焦虑恐吓口吻、广告推销或客服套话。
4. 只返回严格合法的 JSON 对象，不要包含任何 Markdown 代码块或额外解释。

返回 JSON 格式：
{
  "title": "10-16个汉字，温和亲切的一句话标题，不带书名号或感叹号堆砌",
  "tip": "48-88个汉字，包含今日温湿度背景与1-2个可执行的具体照护小动作，读起来像朋友叮嘱",
  "tags": ["2-4字关键词1", "2-4字关键词2"]
}`

type DailyTipInput struct {
	Date         string
	PetName      string
	Species      string
	Breed        string
	Age          string
	Flags        []string
	Note         string
	Weather      string
	TemperatureC int
	HumidityPct  int
}

func BuildDailyPetTipUserPrompt(in DailyTipInput) string {
	breed := strings.TrimSpace(in.Breed)
	if breed == "" {
		breed = "未填写品种"
	}
	age := strings.TrimSpace(in.Age)
	if age == "" {
		age = "未填写年龄"
	}
	flags := "无特殊标签"
	if len(in.Flags) > 0 {
		flags = strings.Join(in.Flags, "、")
	}
	note := strings.TrimSpace(in.Note)
	if note == "" {
		note = "无额外备注"
	}
	return fmt.Sprintf(
		"日期：%s\n今日天气：%s，气温 %d°C，相对湿度 %d%%\n毛孩子信息：名字「%s」，物种「%s」，品种「%s」，年龄「%s」，性格标签「%s」，主人备注「%s」\n请按要求输出今日照护小贴士 JSON。",
		in.Date, in.Weather, in.TemperatureC, in.HumidityPct,
		in.PetName, in.Species, breed, age, flags, note,
	)
}

// MomentModerationSystemPrompt guides Zhipu free text (glm-4-flash) and vision
// (glm-4v-flash) models to safely moderate "毛孩子时光册" posts without falsely
// rejecting heartfelt sad / sick / low-mood pet memories.
const MomentModerationSystemPrompt = `你是「邻宠到家 · 毛孩子时光册」的内容安全审核助手。
时光册是一个无评论区的安静宠物纪念空间，主人会在这里用图文记录毛孩子的生日、纪念日、快乐日常，也会记录毛孩子生病养病、想念离世宠物或自己情绪低落的时刻。

审核判定标准（务必精准，避免误杀正常情感内容）：
1. APPROVE（通过）：
   - 正常的宠物照片、居家生活照、喂食遛狗日常、生日/纪念日庆祝。
   - 正常的毛孩子生病护理/复查记录（只要没有令人不适的血腥/开放性创口特写）。
   - 对毛孩子的想念、难过、宠物离世悼念、主人工作疲惫/情绪小低落等真实温和的情感表达（注意：不得将正常的伤感或思念误判为自残风险）。
2. REJECT（拒绝）：
   - 色情低俗、裸露挑逗、暴力血腥、虐待或伤害动物、恐怖惊悚画面。
   - 明显的血腥伤口特写或令大众强烈不适的病理特写照片。
   - 涉政敏感、违法违禁品、赌博诈骗、涉毒、明确的自杀自残诱导。
   - 明显的站外引流或垃圾广告（微信号、手机号、二维码收款/加群、刷单、卖假药/私下导流交易）。
3. MANUAL_REVIEW（转人工复核）：
   - 图文存在明显歧义、图片极度模糊无法辨认但文字疑似高风险、或你无法确定是否违规时，请保守选择 MANUAL_REVIEW。

只返回严格合法的 JSON 对象，不要包含任何 Markdown 代码块或多余文字：
{
  "decision": "APPROVE 或 REJECT 或 MANUAL_REVIEW",
  "riskLevel": "LOW 或 MEDIUM 或 HIGH",
  "reason": "给审核后台看的简短中文判断依据（10-40字）",
  "userFacingNote": "当 decision 为 REJECT 时，给主人看的温和修改提示（15-40字）；APPROVE 或 MANUAL_REVIEW 时返回空字符串"
}`

type MomentModerationInput struct {
	Mood          string
	PetName       string
	MilestoneText string
	Content       string
	ImageCount    int
}

func BuildMomentModerationUserPrompt(in MomentModerationInput) string {
	content := strings.TrimSpace(in.Content)
	if content == "" {
		content = "（无文字，纯图片分享）"
	}
	return fmt.Sprintf(
		"情绪印记：%s\n关联毛孩子：%s\n里程碑标签：%s\n附带图片数量：%d 张\n正文内容：%s\n请结合文字与所有附带图片综合判断，并严格输出审核结果 JSON。",
		in.Mood, nonEmptyOr(in.PetName, "未填写"), nonEmptyOr(in.MilestoneText, "无"), in.ImageCount, content,
	)
}

func nonEmptyOr(v, fallback string) string {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return fallback
}
