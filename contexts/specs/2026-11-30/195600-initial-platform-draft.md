# SPEC & DEVELOPMENT PLAN — Quiz Platform



Đề xuất kiến trúc

Go + Vue 3 + TypeScript



## **1. Tổng quan dự án**

### **1.1. Mục tiêu**

Xây dựng một nền tảng Quiz đa dạng, cho phép người dùng tạo, quản lý và tham gia các trò chơi hỏi đáp với nhiều hình thức khác nhau:

- Chơi Quiz cá nhân.
- Chơi Quiz tương tác.
- Thi đấu Quiz.
- Chơi Quiz theo vòng, cấp độ và cốt truyện.
- Tổ chức Quiz tương tác nhóm.
- Chơi các thể loại Quiz sáng tạo và đặc biệt.

Điểm quan trọng trong thiết kế là không xây dựng mỗi kiểu chơi thành một ứng dụng riêng. Thay vào đó, cần có một **Quiz Engine** làm trung tâm, kết hợp với các cơ chế câu hỏi, luật chơi, tính điểm và quản lý phiên chơi.

### **1.2. Định hướng sản phẩm**

# **Quiz Platform**

Create · Play · Compete · Collaborate

**Solo Quiz**

Chơi cá nhân

**Interactive**

Tương tác

**Competition**

Thi đấu

**Multiplayer**

Nhiều người chơi

**Core Quiz Engine**

Question · Rules · Scoring · Session · Events

Go Backend

Vue 3

Database

## **2. Công nghệ đề xuất**

Vue 3 hoàn toàn phù hợp để xây dựng Quiz Platform. Đây là lựa chọn tốt cho ứng dụng có nhiều trạng thái giao diện, tương tác kéo thả, bộ đếm thời gian, animation và cập nhật realtime.

### **2.1. Technology Stack**

| Thành phần         | Công nghệ                     | Vai trò                     |
| ------------------ | ----------------------------- | --------------------------- |
| Backend            | Go                            | Business logic, Quiz Engine |
| Frontend           | Vue 3                         | Giao diện người chơi        |
| Language           | TypeScript                    | Type safety                 |
| Build              | Vite                          | Development/build           |
| State              | Pinia                         | Quản lý trạng thái          |
| Routing            | Vue Router                    | Điều hướng                  |
| UI                 | Tailwind CSS                  | Styling                     |
| Components         | Reka UI / shadcn-vue          | UI primitives               |
| Animation          | Motion for Vue / GSAP         | Animation                   |
| Drag & Drop        | VueUse + SortableJS           | Tương tác                   |
| Realtime           | WebSocket                     | Multiplayer                 |
| Database           | PostgreSQL                    | Dữ liệu chính               |
| Cache              | Redis                         | Session, leaderboard        |
| Message processing | Redis Streams (giai đoạn đầu) | Event processing            |
| File storage       | S3-compatible / MinIO         | Ảnh, audio, video           |
| Deployment         | Docker                        | Containerization            |

### **2.2. Các thư viện frontend nên sử dụng**

[Conditional Rendering - vue.js](https://images.openai.com/static-rsc-4/7EIFzlALmOs42umwU0PgTsnm2x9uQepeyIjscXvpre91rvPWQM6_9Xi93pc2ZqvEHc-VH7Yw1U7aRkG1j6gAJmgrWKEj2Lf3-XJqP40d0mxXeQImICmeV5Pij7xZc1hSc49Nqj9EtygYT8HYaGISRGQ4gLTzSa-MpQPxA1XXNJE?purpose=inline)

**Vue 3**

Composition API, component-based UI.

[Documentation](https://vuejs.org/?utm_source=chatgpt.com)

[Pinia详解-CSDN博客](https://images.openai.com/static-rsc-4/bDdaeq8jj0NOfYOuIHtwO8N1kBvC2Ccrvg0yfNjqKKJ_zOemkHQz0Brchl4VwlS1MBqy9V-z6qG6m1N17XpnRsHuFXJY6d2oQHEdtv-7xJ5Wh1QZg35Uk3hq9WIXn7ZK5wLhOksNYtyHzvWPux_l5hlHPH7i57QbzlH9cwxmnb0?purpose=inline)

**Pinia**

Quản lý trạng thái Quiz, session và người chơi.

[Documentation](https://pinia.vuejs.org/?utm_source=chatgpt.com)

[ნიკა შველიძე — Full Stack Developer | diveloper.digital](https://images.openai.com/static-rsc-4/ol8k788N5QFZF0wK-hIXJmGU3Ly5J9oiSSh3VsGQA5QxXefOhztgRso4MzIhtAD_qNXDkN7blFLBW0TvxCrmTyir8YfEGMDdLceE14CzqTxtVx5rpH95LxsW_oMx7mqbcw6JorlolsTLg5bgkIZqQKUFEui4v6yXSDv5adF5lkE?purpose=inline)

**GSAP**

Animation chuyển câu hỏi, hiệu ứng điểm và chiến thắng.

[Documentation](https://gsap.com/?utm_source=chatgpt.com)

[SortableJS](https://images.openai.com/static-rsc-4/3hvGdi22WlDeEBumQc14ZYEYUigFNqPk9maZf511WrpToRtBo1AUJmS_Yq-dT1j5KkOwg315W-CmaX92D0gJpQQ5rnOL1sdzwknMThHdaOM6fThWy51h4RlJNDvlcPjS7Afnx45Vd0zg9KArSatzdsmacqXsWf4Ys8DVXAZup7U?purpose=inline)

**SortableJS**

Matching, ordering, drag-and-drop questions.

[Documentation](https://sortablejs.github.io/Sortable/?utm_source=chatgpt.com)

**Khuyến nghị:** Vue 3 + TypeScript + Vite + Pinia là bộ khung chính. Không nên phụ thuộc quá nhiều vào một UI framework vì Quiz có nhiều loại giao diện tương tác chuyên biệt.

## **3. Phân loại hệ thống Quiz**

Đây là phần quan trọng nhất của sản phẩm. Cần phân biệt các khái niệm để tránh thiết kế database và backend bị phụ thuộc vào từng chế độ chơi.

### **3.1. Question Types – Kiểu câu hỏi**

Định nghĩa cách người chơi tương tác và gửi câu trả lời.

| Type            | Mô tả                         | Độ ưu tiên |
| --------------- | ----------------------------- | ---------- |
| Single Choice   | Chọn một đáp án               | P0         |
| Multiple Choice | Chọn nhiều đáp án             | P0         |
| True / False    | Đúng hoặc sai                 | P0         |
| Short Answer    | Trả lời ngắn                  | P0         |
| Fill in Blank   | Điền từ còn thiếu             | P0         |
| Matching        | Nối các cặp                   | P1         |
| Ordering        | Sắp xếp thứ tự                | P1         |
| Drag & Drop     | Kéo thả                       | P1         |
| Image Choice    | Chọn đáp án bằng hình         | P1         |
| Audio Question  | Nghe và trả lời               | P2         |
| Video Question  | Xem video và trả lời          | P2         |
| Crossword       | Giải ô chữ                    | P2         |
| Word Search     | Tìm từ                        | P2         |
| Hotspot         | Nhấn vào vị trí trên hình ảnh | P2         |
| Ranking         | Xếp hạng các lựa chọn         | P2         |

P0: MVP. P1: mở rộng sớm. P2: mở rộng sau.

Mỗi loại câu hỏi nên có một schema riêng, nhưng tuân theo một interface chung.

Ví dụ:

```
{
  "id": "question_001",
  "type": "single_choice",
  "content": {
    "text": "Thủ đô của Việt Nam là gì?"
  },
  "options": [
    { "id": "a", "text": "Hà Nội" },
    { "id": "b", "text": "Đà Nẵng" },
    { "id": "c", "text": "TP. Hồ Chí Minh" }
  ],
  "answer": {
    "correctOptionIds": ["a"]
  },
  "settings": {
    "timeLimit": 20,
    "points": 100
  }
}
```

Đối với Matching, Ordering, Drag & Drop, schema `content` và `answer` sẽ có cấu trúc khác nhau.

Không nên sử dụng một cấu trúc đáp án cố định cho mọi loại câu hỏi.

### **3.2. Game Modes – Chế độ chơi**

| Nhóm        | Game Mode          | Cách chơi                        |
| ----------- | ------------------ | -------------------------------- |
| Solo        | Classic            | Chơi tuần tự                     |
| Solo        | Practice           | Luyện tập không giới hạn         |
| Solo        | Time Attack        | Trả lời trong thời gian giới hạn |
| Solo        | Survival           | Sai là kết thúc                  |
| Interactive | Matching           | Nối đáp án                       |
| Interactive | Ordering           | Sắp xếp                          |
| Interactive | Drag & Drop        | Kéo thả                          |
| Competitive | Speed Race         | Ai trả lời nhanh hơn             |
| Competitive | Knockout           | Loại người chơi                  |
| Competitive | Battle Royale      | Thi đấu nhiều người              |
| Competitive | 1v1                | Đối đầu                          |
| Competitive | Team Battle        | Đấu đội                          |
| Round-based | Millionaire        | Câu hỏi tăng độ khó              |
| Round-based | Jeopardy           | Chọn chủ đề và điểm              |
| Round-based | Treasure Hunt      | Mở khóa manh mối                 |
| Round-based | Escape Room        | Giải câu đố                      |
| Social      | Live Quiz          | Cùng tham gia                    |
| Social      | Team Collaboration | Thảo luận nhóm                   |
| Social      | Majority Guess     | Đoán đáp án đa số                |
| Special     | Betting            | Cược điểm                        |
| Special     | Confidence         | Đánh giá độ tự tin               |
| Special     | Adaptive           | Thích nghi độ khó                |

### **3.3. Session Modes – Cách tổ chức phiên chơi**

- Solo: Một người chơi.
- Multiplayer: Nhiều người chơi độc lập.
- Team: Nhiều đội.
- Host & Participants: Một người dẫn chương trình, nhiều người chơi.
- Asynchronous: Người chơi không cần online cùng lúc.

Ba lớp này phải độc lập:

**Question Type**

Single Choice

**Game Mode**

Speed Race

**Session Mode**

Team

**Quiz Session**

Team Speed Race với câu hỏi Single Choice

Nhờ vậy, hệ thống có thể kết hợp nhiều kiểu chơi mà không cần tạo thêm một backend riêng cho từng loại.

## **4. Functional Requirements**

### **4.1. User & Account Management**

- Đăng ký, đăng nhập, đăng xuất.
- OAuth (Google, GitHub).
- Hồ sơ cá nhân.
- Avatar, nickname.
- Lịch sử chơi.
- Thành tích, điểm và huy hiệu.
- Bạn bè và danh sách người chơi.
- Phân quyền người dùng.

Các vai trò cơ bản:

- Guest: Tham gia bằng mã phòng.
- Player: Người chơi.
- Creator: Người tạo Quiz.
- Host: Người điều hành phòng.
- Admin: Quản trị hệ thống.

### **4.2. Quiz Management**

Core module

Chức năng:

- Tạo Quiz mới.
- Chỉnh sửa và xóa Quiz.
- Nhân bản Quiz.
- Lưu nháp.
- Công khai hoặc riêng tư.
- Thêm câu hỏi.
- Sắp xếp câu hỏi.
- Phân nhóm theo chủ đề.
- Thiết lập thời gian và điểm.
- Import/Export JSON.
- Upload hình ảnh, audio và video.
- Preview trước khi xuất bản.
- Chia sẻ Quiz bằng link.

Một Quiz nên có các thuộc tính:

```
{
  "title": "General Knowledge",
  "description": "Kiểm tra kiến thức tổng hợp",
  "categoryId": "general",
  "visibility": "public",
  "difficulty": "medium",
  "questions": [],
  "settings": {
    "shuffleQuestions": true,
    "shuffleAnswers": true,
    "showExplanation": true,
    "allowRetry": true
  }
}
```

### **4.3. Quiz Game Engine**

Đây là module trung tâm.

Các trách nhiệm:

1. Khởi tạo game.
2. Kiểm tra điều kiện bắt đầu.
3. Quản lý trạng thái game.
4. Phân phối câu hỏi.
5. Nhận câu trả lời.
6. Kiểm tra đáp án.
7. Tính điểm.
8. Quản lý thời gian.
9. Chuyển câu hỏi.
10. Kết thúc game.
11. Tổng hợp kết quả.
12. Phát sự kiện realtime.

Các trạng thái chính:

\#chatgpt-mermaid-\_r_lh\_{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;fill:rgb(13, 13, 13);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_lh\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_lh\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_lh\_ .error-icon{fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_lh\_ .error-text{fill:rgb(13, 13, 13);stroke:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_lh\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_lh\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_lh\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_lh\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_lh\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_lh\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ .marker.cross{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ svg{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;}#chatgpt-mermaid-\_r_lh\_ p{margin:0;}#chatgpt-mermaid-\_r_lh\_ defs [id$="-barbEnd"]{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ g.stateGroup text{fill:rgb(83, 154, 248);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_lh\_ g.stateGroup text{fill:rgb(13, 13, 13);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_lh\_ g.stateGroup .state-title{font-weight:bolder;fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ g.stateGroup rect{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_lh\_ g.stateGroup line{stroke:rgb(143, 143, 143);stroke-width:1;}#chatgpt-mermaid-\_r_lh\_ .transition{stroke:rgb(143, 143, 143);stroke-width:1;fill:none;}#chatgpt-mermaid-\_r_lh\_ .stateGroup .composit{fill:transparent;border-bottom:1px;}#chatgpt-mermaid-\_r_lh\_ .stateGroup .alt-composit{fill:#e0e0e0;border-bottom:1px;}#chatgpt-mermaid-\_r_lh\_ .state-note{stroke:rgb(107, 198, 127);fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_lh\_ .state-note text{fill:rgb(13, 13, 13);stroke:none;font-size:10px;}#chatgpt-mermaid-\_r_lh\_ .stateLabel .box{stroke:none;stroke-width:0;fill:rgb(222, 234, 251);opacity:0.5;}#chatgpt-mermaid-\_r_lh\_ .edgeLabel .label rect{fill:rgb(222, 234, 251);opacity:0.5;}#chatgpt-mermaid-\_r_lh\_ .edgeLabel{background-color:rgb(252, 252, 252);text-align:center;}#chatgpt-mermaid-\_r_lh\_ .edgeLabel p{background-color:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_lh\_ .edgeLabel rect{opacity:0.5;background-color:rgb(252, 252, 252);fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_lh\_ .edgeLabel .label text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .label div .edgeLabel{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .stateLabel text{fill:rgb(13, 13, 13);font-size:10px;font-weight:bold;}#chatgpt-mermaid-\_r_lh\_ .node circle.state-start{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ .node .fork-join{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ .node circle.state-end{fill:rgb(83, 154, 248);stroke:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_lh\_ .end-state-inner{fill:transparent;stroke-width:1.5;}#chatgpt-mermaid-\_r_lh\_ .node rect{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_lh\_ .node polygon{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_lh\_ [id$="-barbEnd"]{fill:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_lh\_ .statediagram-cluster rect{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_lh\_ .cluster-label,#chatgpt-mermaid-\_r_lh\_ .nodeLabel{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .statediagram-cluster rect.outer{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_lh\_ .statediagram-state .divider{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_lh\_ .statediagram-state .title-state{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_lh\_ .statediagram-cluster.statediagram-cluster .inner{fill:transparent;}#chatgpt-mermaid-\_r_lh\_ .statediagram-cluster.statediagram-cluster-alt .inner{fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_lh\_ .statediagram-cluster .inner{rx:0;ry:0;}#chatgpt-mermaid-\_r_lh\_ .statediagram-state rect.basic{rx:5px;ry:5px;}#chatgpt-mermaid-\_r_lh\_ .statediagram-state rect.divider{stroke-dasharray:10,10;fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_lh\_ .note-edge{stroke-dasharray:5;}#chatgpt-mermaid-\_r_lh\_ .statediagram-note rect{fill:rgb(243, 243, 243);stroke:rgb(107, 198, 127);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_lh\_ .statediagram-note rect{fill:rgb(243, 243, 243);stroke:rgb(107, 198, 127);stroke-width:1px;rx:0;ry:0;}#chatgpt-mermaid-\_r_lh\_ .statediagram-note text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .statediagram-note .nodeLabel{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ .statediagram .edgeLabel{color:red;}#chatgpt-mermaid-\_r_lh\_ [id$="-dependencyStart"],#chatgpt-mermaid-\_r_lh\_ [id$="-dependencyEnd"]{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);stroke-width:1;}#chatgpt-mermaid-\_r_lh\_ .statediagramTitleText{text-anchor:middle;font-size:18px;fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].statediagram-cluster rect{fill:rgb(222, 234, 251);stroke:url(#chatgpt-mermaid-\_r_lh\_-gradient);stroke-width:1;}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].statediagram-cluster rect.outer{rx:5px;ry:5px;filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ .node .neo-node{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_lh\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_lh\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node .neo-line path{stroke:rgb(83, 154, 248);filter:none;}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_lh\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_lh\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_lh\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_lh\_ :root{--mermaid-font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";}WaitingStartingInProgressQuestionEndedRoundEndedCompletedPausedCancelled

Lưu ý: Đây là lifecycle tổng quát. Một số game mode như Practice hoặc Asynchronous có thể sử dụng lifecycle riêng.

### **4.4. Scoring Engine**

Không hardcode cách tính điểm trong từng loại câu hỏi.

Nên hỗ trợ các chiến lược:

- Fixed Score: Điểm cố định.
- Speed Bonus: Thưởng tốc độ.
- Streak Bonus: Thưởng trả lời liên tiếp đúng.
- Difficulty Multiplier: Hệ số độ khó.
- Negative Score: Trừ điểm.
- Confidence Multiplier: Hệ số tự tin.
- Team Score: Tổng điểm đội.
- Wager Score: Điểm theo mức cược.

Ví dụ:

```
Final Score =
    Base Points
    + Speed Bonus
    + Streak Bonus
    + Difficulty Bonus
    - Penalty
```

Công thức cụ thể phải được cấu hình theo Game Mode.

### **4.5. Multiplayer & Realtime**

Core module

Các chức năng:

- Tạo phòng.
- Tham gia bằng Room Code.
- QR Code để tham gia.
- Lobby chờ người chơi.
- Host bắt đầu trận.
- Đồng bộ câu hỏi.
- Đồng hồ đếm ngược.
- Đồng bộ trạng thái trả lời.
- Leaderboard realtime.
- Chia đội tự động hoặc thủ công.
- Kick người chơi.
- Reconnect khi mất kết nối.
- Kết thúc phòng.

Sử dụng WebSocket để đồng bộ.

Các event đề xuất:

| Event                | Hướng           | Ý nghĩa            |
| -------------------- | --------------- | ------------------ |
| `room:join`          | Client → Server | Tham gia phòng     |
| `room:leave`         | Client → Server | Rời phòng          |
| `room:state`         | Server → Client | Trạng thái phòng   |
| `game:start`         | Server → Client | Bắt đầu            |
| `question:show`      | Server → Client | Hiển thị câu hỏi   |
| `answer:submit`      | Client → Server | Gửi đáp án         |
| `answer:result`      | Server → Client | Kết quả            |
| `timer:tick`         | Server → Client | Đồng hồ            |
| `leaderboard:update` | Server → Client | Cập nhật bảng điểm |
| `game:finish`        | Server → Client | Kết thúc           |

**Nguyên tắc quan trọng:** Server là authoritative. Client không được tự quyết định điểm số, thời gian còn lại hoặc đáp án đúng.

### **4.6. Result & Analytics**

- Tổng số câu hỏi.
- Số câu đúng, sai và bỏ qua.
- Tỷ lệ chính xác.
- Thời gian trung bình.
- Điểm số.
- Thứ hạng.
- Biểu đồ hiệu suất.
- Phân tích câu hỏi khó.
- Lịch sử các lần chơi.
- So sánh kết quả giữa các lần chơi.

### **4.7. Gamification**

- XP.
- Level.
- Achievement.
- Badge.
- Daily Challenge.
- Streak.
- Ranking.
- Global Leaderboard.
- Weekly Leaderboard.
- Seasonal Events.

Không nên đưa toàn bộ gamification vào MVP. Trước tiên cần hoàn thiện gameplay và scoring.

## **5. Backend Architecture – Go**

### **5.1. Kiến trúc đề xuất**

Tôi đề xuất **Modular Monolith**, chưa cần Microservices.

Lý do:

- Quiz Engine có nhiều logic liên quan chặt chẽ.
- Realtime multiplayer cần chia sẻ trạng thái phiên chơi.
- Dễ phát triển và debug hơn khi sản phẩm còn ở giai đoạn đầu.
- Có thể tách các module thành service độc lập khi tải tăng.

\#chatgpt-mermaid-\_r_nj\_{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;fill:rgb(13, 13, 13);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_nj\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_nj\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_nj\_ .error-icon{fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_nj\_ .error-text{fill:rgb(13, 13, 13);stroke:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_nj\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_nj\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_nj\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_nj\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_nj\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_nj\_ .marker.cross{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_nj\_ svg{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;}#chatgpt-mermaid-\_r_nj\_ p{margin:0;}#chatgpt-mermaid-\_r_nj\_ .label{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .cluster-label text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .cluster-label span{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_nj\_ .label text,#chatgpt-mermaid-\_r_nj\_ span{fill:rgb(13, 13, 13);color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .node rect,#chatgpt-mermaid-\_r_nj\_ .node circle,#chatgpt-mermaid-\_r_nj\_ .node ellipse,#chatgpt-mermaid-\_r_nj\_ .node polygon,#chatgpt-mermaid-\_r_nj\_ .node path{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .rough-node .label text,#chatgpt-mermaid-\_r_nj\_ .node .label text,#chatgpt-mermaid-\_r_nj\_ .image-shape .label,#chatgpt-mermaid-\_r_nj\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_nj\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .rough-node .label,#chatgpt-mermaid-\_r_nj\_ .node .label,#chatgpt-mermaid-\_r_nj\_ .image-shape .label,#chatgpt-mermaid-\_r_nj\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_nj\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_nj\_ .root .anchor path{fill:rgb(143, 143, 143)!important;stroke-width:0;stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_nj\_ .arrowheadPath{fill:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_nj\_ .edgePath .path{stroke:rgb(143, 143, 143);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .flowchart-link{stroke:rgb(143, 143, 143);fill:none;}#chatgpt-mermaid-\_r_nj\_ .edgeLabel{background-color:rgb(252, 252, 252);text-align:center;}#chatgpt-mermaid-\_r_nj\_ .edgeLabel p{background-color:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_nj\_ .edgeLabel rect{opacity:0.5;background-color:rgb(252, 252, 252);fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_nj\_ .labelBkg{background-color:rgba(252, 252, 252, 0.5);}#chatgpt-mermaid-\_r_nj\_ .cluster rect{fill:rgb(243, 243, 243);stroke:rgba(0, 0, 0, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .cluster text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ .cluster span{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:12px;background:rgb(243, 243, 243);border:1px solid rgba(0, 0, 0, 0.1);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_nj\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_nj\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_nj\_ .icon-shape,#chatgpt-mermaid-\_r_nj\_ .image-shape{background-color:rgb(252, 252, 252);text-align:center;}#chatgpt-mermaid-\_r_nj\_ .icon-shape p,#chatgpt-mermaid-\_r_nj\_ .image-shape p{background-color:rgb(252, 252, 252);padding:2px;}#chatgpt-mermaid-\_r_nj\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_nj\_ .image-shape .label rect{opacity:0.5;background-color:rgb(252, 252, 252);fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_nj\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_nj\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_nj\_ .node .neo-node{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_nj\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_nj\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node .neo-line path{stroke:rgb(83, 154, 248);filter:none;}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_nj\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_nj\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_nj\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_nj\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_nj\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(0, 79, 153);}#chatgpt-mermaid-\_r_nj\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(0, 79, 153);}#chatgpt-mermaid-\_r_nj\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_nj\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_nj\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(245, 250, 255);stroke:rgb(206, 219, 229);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .node rect,#chatgpt-mermaid-\_r_nj\_ .node circle,#chatgpt-mermaid-\_r_nj\_ .node ellipse,#chatgpt-mermaid-\_r_nj\_ .node polygon,#chatgpt-mermaid-\_r_nj\_ .node path{fill:rgb(229, 243, 255);stroke:rgba(0, 0, 0, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_nj\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_nj\_ .mermaid-decision .label-container{fill:rgb(245, 250, 255);stroke:rgb(206, 219, 229);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_nj\_ .edgePaths .flowchart-link{stroke:rgb(143, 143, 143);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_nj\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_nj\_ :root{--mermaid-font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";}Go Modular MonolithAuth ModuleQuiz ManagementQuestion EngineGame EngineGame Rules EngineScoring EngineRoom ManagementResult & AnalyticsEvent DispatcherVue 3 ClientWebSocket GatewayHTTP API GatewayPostgreSQLRedisS3 / MinIO

### **5.2. Go Technology Stack**

| Thành phần        | Đề xuất                                |
| ----------------- | -------------------------------------- |
| HTTP Framework    | Gin hoặc Chi                           |
| WebSocket         | Gorilla WebSocket hoặc coder/websocket |
| Database          | PostgreSQL                             |
| ORM / Query       | sqlc + pgx                             |
| Migration         | golang-migrate                         |
| Cache             | go-redis                               |
| Validation        | go-playground/validator                |
| Authentication    | JWT + Refresh Token                    |
| Logging           | Zap hoặc slog                          |
| Configuration     | Viper hoặc envconfig                   |
| Testing           | Go testing + Testify                   |
| API Documentation | OpenAPI / Swagger                      |

Tôi nghiêng về Chi + pgx + sqlc để giữ backend gọn, kiểm soát SQL tốt và tránh phụ thuộc ORM quá nhiều.

### **5.3. Cấu trúc thư mục Backend**

```
backend/
├── cmd/
│   └── server/
│       └── main.go
│
├── internal/
│   ├── platform/
│   │   ├── database/
│   │   ├── redis/
│   │   ├── websocket/
│   │   ├── storage/
│   │   └── logger/
│   │
│   ├── modules/
│   │   ├── auth/
│   │   ├── user/
│   │   ├── quiz/
│   │   ├── question/
│   │   ├── game/
│   │   │   ├── engine/
│   │   │   ├── lifecycle/
│   │   │   ├── rules/
│   │   │   └── modes/
│   │   ├── room/
│   │   ├── scoring/
│   │   ├── leaderboard/
│   │   ├── team/
│   │   ├── result/
│   │   ├── achievement/
│   │   └── analytics/
│   │
│   ├── shared/
│   │   ├── errors/
│   │   ├── events/
│   │   ├── types/
│   │   └── utils/
│   │
│   └── config/
│
├── migrations/
├── queries/
├── api/
│   └── openapi.yaml
├── tests/
├── Dockerfile
└── go.mod
```

Không nên tạo một package chung chứa toàn bộ business logic. Mỗi module nên quản lý domain, service, repository và transport của chính nó.

### **5.4. Thiết kế Quiz Engine theo Plugin/Strategy**

Đây là quyết định kiến trúc quan trọng.

Không nên viết:

```
if mode == "speed" {
    // Speed quiz
} else if mode == "millionaire" {
    // Millionaire quiz
} else if mode == "knockout" {
    // Knockout quiz
}
```

Cách này sẽ khiến Game Engine trở nên khó bảo trì khi số lượng mode tăng lên.

Nên sử dụng interface:

```
type GameMode interface {
    ID() string

    Validate(config GameConfig) error

    Initialize(ctx context.Context, session *Session) error

    OnAnswer(
        ctx context.Context,
        session *Session,
        answer *Answer,
    ) error

    OnQuestionEnd(
        ctx context.Context,
        session *Session,
    ) error

    OnRoundEnd(
        ctx context.Context,
        session *Session,
    ) error

    IsFinished(session *Session) bool
}
```

Các implementation:

```
GameMode
├── ClassicMode
├── PracticeMode
├── TimeAttackMode
├── SurvivalMode
├── SpeedRaceMode
├── KnockoutMode
├── BattleRoyaleMode
├── MillionaireMode
├── JeopardyMode
├── TreasureHuntMode
└── EscapeRoomMode
```

Tương tự, thiết kế interface cho Question Type và Scoring Strategy.

Một điểm cần lưu ý: không phải mọi Game Mode đều cần toàn bộ lifecycle hooks. Có thể bổ sung các interface nhỏ hơn như `AnswerHandler`, `RoundHandler`, `TeamHandler` khi cần để tránh interface quá lớn.

### **5.5. Cơ chế xử lý Realtime**

Mô hình nên sử dụng:

- WebSocket Gateway nhận kết nối.
- Room Manager quản lý người chơi trong phòng.
- Game Engine quản lý trạng thái phiên.
- Redis lưu trạng thái tạm thời và đồng bộ giữa các backend instance.
- PostgreSQL lưu kết quả cuối cùng và dữ liệu bền vững.

Không nên lưu toàn bộ trạng thái game chỉ trong RAM của một Go process vì sẽ gặp vấn đề khi restart hoặc chạy nhiều instance.

Cần có:

- Sequence number cho event.
- Idempotency key cho câu trả lời.
- Server-side deadline.
- Reconnect và resync state.
- Cơ chế chống gửi câu trả lời trùng.
- Snapshot và event persistence cho các phiên quan trọng.

## **6. Database Design**

### **6.1. Các nhóm bảng chính**

| Nhóm         | Tables                                      |
| ------------ | ------------------------------------------- |
| User         | users, profiles, user_settings              |
| Quiz         | quizzes, quiz_categories, quiz_tags         |
| Question     | questions, question_options, question_media |
| Game         | game_modes, game_sessions, game_rounds      |
| Player       | session_players, player_answers             |
| Room         | rooms, room_members                         |
| Team         | teams, team_members                         |
| Scoring      | score_events, player_scores                 |
| Result       | game_results, result_details                |
| Ranking      | leaderboard_entries                         |
| Gamification | achievements, user_achievements             |
| Media        | media_assets                                |

### **6.2. Quan hệ dữ liệu**

\#chatgpt-mermaid-\_r_of\_{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;fill:rgb(13, 13, 13);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_of\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_of\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_of\_ .error-icon{fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_of\_ .error-text{fill:rgb(13, 13, 13);stroke:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_of\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_of\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_of\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_of\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_of\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_of\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_of\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_of\_ .marker.cross{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_of\_ svg{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;}#chatgpt-mermaid-\_r_of\_ p{margin:0;}#chatgpt-mermaid-\_r_of\_ .entityBox{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_of\_ .relationshipLabelBox{fill:rgb(243, 243, 243);opacity:0.7;background-color:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_of\_ .relationshipLabelBox rect{opacity:0.5;}#chatgpt-mermaid-\_r_of\_ .labelBkg{background-color:rgba(243, 243, 243, 0.5);}#chatgpt-mermaid-\_r_of\_ .edgeLabel{background-color:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_of\_ .edgeLabel .label rect{fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_of\_ .edgeLabel .label text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_of\_ .edgeLabel .label{fill:rgb(83, 154, 248);font-size:14px;}#chatgpt-mermaid-\_r_of\_ .label{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_of\_ .edge-pattern-dashed{stroke-dasharray:8,8;}#chatgpt-mermaid-\_r_of\_ .node rect,#chatgpt-mermaid-\_r_of\_ .node circle,#chatgpt-mermaid-\_r_of\_ .node ellipse,#chatgpt-mermaid-\_r_of\_ .node polygon{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_of\_ .relationshipLine{stroke:rgb(143, 143, 143);stroke-width:1px;fill:none;}#chatgpt-mermaid-\_r_of\_ .marker{fill:none!important;stroke:rgb(143, 143, 143)!important;stroke-width:1;}#chatgpt-mermaid-\_r_of\_ [data-look=neo].labelBkg{background-color:rgba(243, 243, 243, 0.5);}#chatgpt-mermaid-\_r_of\_ .node .neo-node{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_of\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_of\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_of\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node .neo-line path{stroke:rgb(83, 154, 248);filter:none;}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_of\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_of\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_of\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_of\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_of\_ :root{--mermaid-font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";}USERSQUIZZESQUESTIONSQUESTION_OPTIONSGAME_SESSIONSGAME_ROUNDSSESSION_PLAYERSPLAYER_ANSWERSROOMSROOM_MEMBERSGAME_RESULTScreatescontainshaslaunchescontainshassubmitsreceiveshosted_incontainsproducesowns

### **6.3. Thiết kế dữ liệu linh hoạt**

Một số bảng nên dùng JSONB:

- `questions.content`
- `questions.answer_schema`
- `questions.settings`
- `game_sessions.config`
- `game_rounds.config`
- `game_modes.default_config`

Ví dụ `game_sessions.config`:

```
{
  "mode": "speed_race",
  "sessionType": "team",
  "rules": {
    "timeLimit": 20,
    "basePoints": 100,
    "speedBonus": true,
    "negativeScoring": false
  },
  "teamSettings": {
    "teamCount": 2,
    "membersPerTeam": 4
  }
}
```

Lưu ý: Đáp án đúng không được gửi đến frontend trước khi câu hỏi kết thúc. Nên tách dữ liệu công khai của câu hỏi và dữ liệu chấm điểm nội bộ ở backend.

## **7. Frontend Architecture – Vue 3**

### **7.1. Phân chia giao diện**

Tôi đề xuất chia frontend thành 4 khu vực.

[GK Knowledge Hub — built with AI on Blink](https://images.openai.com/static-rsc-4/LdgT4vgWBmi-vjxMH9JIwD_Rf2v8fF1e6FnwNOjcRnzJr1R2zzjbXXOA7C6tj23SQ8KPdvO635cFepKOTnmZwtOJWmaWv_oE06_YrRcOSKdlZnb69MvN-uW-om4s6-6mGUa0POBhcK_P9MPF6o-JJi7QBXtJDt8cJcedAiN4Jeg?purpose=inline)

**1. User Dashboard**

- Trang chủ.
- Khám phá Quiz.
- Quiz đã tạo.
- Lịch sử chơi.
- Hồ sơ và thành tích.

[First steps - Qzzr Help Center](https://images.openai.com/static-rsc-4/agx3Ljn8roj5LDATnr1_bCqJaLUmdL7kyQ3LUuvtuKKa7bfZ5yRSvjmQroYHwjCepGo_a7eH5GymoN1x8FdE_jtdsT7X2WuUQ7j6jTOueYDYYE9XgYBZiB0QwNmC9Z5EjD8OQ2NAVGuyWlQK1P_FVeoSP_JFH2wpiQTg2igtCAE?purpose=inline)

**2. Quiz Builder**

- Tạo và chỉnh sửa câu hỏi.
- Chọn Question Type.
- Thiết lập luật chơi.
- Upload media.
- Preview.

[Kahoot! Accessibility Features & Conformance Report | Kahoot!](https://images.openai.com/static-rsc-4/udv3qDAmOyyBv4fgvQHvz8Tp7vrEzzpcSXc2xGeV6ZinaWg0yaZ_06n9sYDa2Sb_nARI51wJ_CAY396ahFJ9Dpt_TZ8M8T157Dp6E6X_Mf1CcXVXlI_IKxJFBKknzw7YADS4yB8yn6ripjmMPl2xYxSQK45yrY24ptObXJicZNU?purpose=inline)

**3. Game Interface**

- Màn hình chơi.
- Timer.
- Animation.
- Score.
- Leaderboard.

[antilope-2](https://images.openai.com/static-rsc-4/V-D5V41V6PgfLLYMLP4pS_Ob5ncm6YPaj7k2KA1KMEwS7Baj3P9wB_rjqbsftwacoySnGmwy8zXhycDbfmwboHuB_4KiwMhNksQLKHAKo02VyZb9UdsNKuXIfXpNHWHY0h4uEWH6dNLh-jmIiiIrCrOh-P6Q7ecO3o4qfB-NzPo?purpose=inline)

**4. Host & Multiplayer**

- Room lobby.
- Danh sách người chơi.
- Quản lý đội.
- Điều khiển trận đấu.
- Kết quả trực tiếp.

### **7.2. Component Architecture**

```
src/
├── app/
│   ├── router/
│   ├── layouts/
│   └── providers/
│
├── modules/
│   ├── auth/
│   ├── dashboard/
│   ├── quiz/
│   │   ├── builder/
│   │   ├── editor/
│   │   └── preview/
│   ├── question/
│   │   ├── components/
│   │   ├── types/
│   │   └── renderers/
│   ├── game/
│   │   ├── engine/
│   │   ├── modes/
│   │   ├── components/
│   │   └── composables/
│   ├── room/
│   ├── team/
│   ├── result/
│   └── profile/
│
├── shared/
│   ├── components/
│   ├── composables/
│   ├── services/
│   ├── stores/
│   ├── types/
│   └── utils/
│
├── assets/
└── main.ts
```

### **7.3. Question Renderer**

Frontend cũng nên áp dụng Registry Pattern.

Ví dụ:

```
interface QuestionRenderer {
  type: string

  validate(answer: unknown): boolean

  renderComponent: Component
}
```

Registry:

```
const questionRegistry = {
  single_choice: SingleChoiceRenderer,
  multiple_choice: MultipleChoiceRenderer,
  true_false: TrueFalseRenderer,
  fill_blank: FillBlankRenderer,
  matching: MatchingRenderer,
  ordering: OrderingRenderer,
  drag_drop: DragDropRenderer,
}
```

Khi backend trả về câu hỏi, frontend tìm renderer tương ứng.

Lợi ích:

- Thêm loại câu hỏi không phải sửa toàn bộ game interface.
- Có thể tái sử dụng component trong Builder và Game.
- Dễ phát triển từng loại tương tác độc lập.

### **7.4. State Management**

Nên chia Pinia Store:

| Store            | Trách nhiệm          |
| ---------------- | -------------------- |
| authStore        | Người dùng           |
| quizStore        | Quiz và câu hỏi      |
| builderStore     | Trạng thái chỉnh sửa |
| gameStore        | Trạng thái game      |
| roomStore        | Người chơi và phòng  |
| timerStore       | Đồng hồ hiển thị     |
| leaderboardStore | Bảng điểm            |

`gameStore` không nên tự tính kết quả cuối cùng. Nó chỉ đồng bộ trạng thái do backend cung cấp.

## **8. API Design**

Thiết kế REST API kết hợp WebSocket.

### **8.1. Quiz API**

```
POST   /api/v1/quizzes
GET    /api/v1/quizzes
GET    /api/v1/quizzes/:id
PATCH  /api/v1/quizzes/:id
DELETE /api/v1/quizzes/:id

POST   /api/v1/quizzes/:id/questions
PATCH  /api/v1/questions/:id
DELETE /api/v1/questions/:id

POST   /api/v1/quizzes/:id/publish
POST   /api/v1/quizzes/:id/duplicate
```

### **8.2. Game API**

```
GET    /api/v1/game-modes

POST   /api/v1/sessions
GET    /api/v1/sessions/:id
POST   /api/v1/sessions/:id/start
POST   /api/v1/sessions/:id/answer
POST   /api/v1/sessions/:id/next
POST   /api/v1/sessions/:id/pause
POST   /api/v1/sessions/:id/resume
POST   /api/v1/sessions/:id/finish

GET    /api/v1/sessions/:id/results
GET    /api/v1/sessions/:id/leaderboard
```

### **8.3. Room API**

```
POST   /api/v1/rooms
POST   /api/v1/rooms/join
GET    /api/v1/rooms/:id
POST   /api/v1/rooms/:id/leave
POST   /api/v1/rooms/:id/start
POST   /api/v1/rooms/:id/kick
POST   /api/v1/rooms/:id/teams
```

### **8.4. WebSocket Protocol**

Ví dụ một event:

```
{
  "event": "question:show",
  "version": 1,
  "sessionId": "session_001",
  "sequence": 12,
  "payload": {
    "questionId": "question_001",
    "type": "single_choice",
    "content": {},
    "deadline": "2026-11-30T20:00:00Z"
  }
}
```

Nên thống nhất một event envelope cho tất cả WebSocket events, có version, sequence và payload.

Ngoài ra, cần định nghĩa rõ quyền gửi từng event. Ví dụ, `game:start` chỉ Host hoặc hệ thống được phép thực hiện.

## **9. Development Roadmap**

Tôi đề xuất chia thành 6 phase. Không nên phát triển tất cả các Game Mode cùng lúc.

## **Development roadmap**

1. **Phase 1 – Foundation**

   Priority P0

   Ước tính 1–2 tuần
   - Khởi tạo Go backend.
   - Khởi tạo Vue 3 frontend.
   - Database và migration.
   - Authentication.
   - User management.
   - Docker Compose.
   - API conventions.
2. **Phase 2 – Quiz Builder**

   Priority P0

   Ước tính 2–3 tuần
   - Quiz CRUD.
   - Question management.
   - 5 loại câu hỏi cơ bản.
   - Quiz preview.
   - Import/Export.
   - Media upload.
3. **Phase 3 – Core Game Engine**

   Priority P0

   Ước tính 2–3 tuần
   - Game lifecycle.
   - Question delivery.
   - Answer validation.
   - Scoring Engine.
   - Timer.
   - Solo Quiz.
   - Result calculation.
4. **Phase 4 – Multiplayer**

   Priority P1

   Ước tính 2–3 tuần
   - WebSocket.
   - Room management.
   - Lobby.
   - Live Quiz.
   - Speed Race.
   - Leaderboard realtime.
   - Reconnection.
5. **Phase 5 – Advanced Game Modes**

   Priority P1/P2

   Ước tính 3–5 tuần
   - Matching.
   - Ordering.
   - Drag & Drop.
   - Team Battle.
   - Knockout.
   - Survival.
   - Millionaire.
   - Jeopardy.
   - Treasure Hunt.
   - Escape Room.
6. **Phase 6 – Gamification & Optimization**

   Priority P2

   Ước tính 2–3 tuần
   - Achievement.
   - XP và Level.
   - Daily Challenge.
   - Advanced Analytics.
   - Adaptive Quiz.
   - Performance optimization.
   - Security testing.

**Tổng thời gian ước tính**

# **12–19 tuần**

Ước tính cho một developer toàn thời gian, có thể thay đổi theo độ hoàn thiện UI, số lượng game mode và yêu cầu triển khai.

## **10. MVP Scope – Phiên bản đầu tiên**

Không nên đưa toàn bộ 6 nhóm chơi vào phiên bản đầu tiên.

MVP nên chứng minh được ba khả năng:

1. Người dùng tạo được Quiz.
2. Người dùng có thể chơi Quiz.
3. Nhiều người có thể thi đấu Quiz realtime.

### **MVP đề xuất**

| Module          | Chức năng                      |
| --------------- | ------------------------------ |
| Authentication  | Đăng nhập, đăng ký             |
| Quiz Builder    | Tạo và quản lý Quiz            |
| Question Engine | 5 loại câu hỏi                 |
| Solo Game       | Classic, Practice, Time Attack |
| Multiplayer     | Room, Lobby, Live Quiz         |
| Competitive     | Speed Race, 1v1                |
| Scoring         | Fixed, Speed Bonus, Streak     |
| Result          | Thống kê và kết quả            |
| Leaderboard     | Xếp hạng trong phiên           |

**5 Question Types đầu tiên:**

- Single Choice.
- Multiple Choice.
- True/False.
- Fill in the Blank.
- Matching.

**5 Game Modes đầu tiên:**

- Classic Quiz.
- Practice Quiz.
- Time Attack.
- Speed Race.
- 1v1 Battle.

Sau MVP mới mở rộng các trò chơi có luật phức tạp như Escape Room, Millionaire, Battle Royale.

## **11. Non-functional Requirements**

Các yêu cầu kỹ thuật nên được xác định từ đầu.

| Hạng mục       | Yêu cầu đề xuất                                         |
| -------------- | ------------------------------------------------------- |
| Performance    | API thông thường p95 dưới 300ms                         |
| Realtime       | Event delivery p95 dưới 200ms trong môi trường mục tiêu |
| Scalability    | Hỗ trợ nhiều room độc lập                               |
| Reliability    | Reconnect và đồng bộ lại trạng thái                     |
| Security       | JWT, RBAC, rate limiting                                |
| Anti-cheat     | Server-authoritative scoring                            |
| Data integrity | Không nhận câu trả lời trùng                            |
| Accessibility  | Keyboard navigation                                     |
| Responsive     | Desktop, tablet, mobile                                 |
| Observability  | Structured logging, metrics, tracing                    |

Các con số realtime là mục tiêu ban đầu, cần benchmark thực tế trước khi cam kết.

### **Một số vấn đề kỹ thuật cần giải quyết**

- Người chơi mất mạng giữa câu hỏi.
- Người chơi gửi đáp án nhiều lần.
- Hai câu trả lời được gửi sát deadline.
- Host rời phòng.
- Backend restart giữa trận.
- Người chơi cố tình gửi đáp án sau khi hết giờ.
- Nhiều người cùng trả lời trong một thời điểm.
- Đồng bộ timer giữa các client.

Nên sử dụng timestamp và deadline phía server thay vì tin tưởng đồng hồ của trình duyệt.

## **12. Deployment Architecture**

\#chatgpt-mermaid-\_r_r1\_{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;fill:rgb(13, 13, 13);}@keyframes edge-animation-frame{from{stroke-dashoffset:0;}}@keyframes dash{to{stroke-dashoffset:0;}}#chatgpt-mermaid-\_r_r1\_ .edge-animation-slow{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 50s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_r1\_ .edge-animation-fast{stroke-dasharray:9,5!important;stroke-dashoffset:900;animation:dash 20s linear infinite;stroke-linecap:round;}#chatgpt-mermaid-\_r_r1\_ .error-icon{fill:rgb(243, 243, 243);}#chatgpt-mermaid-\_r_r1\_ .error-text{fill:rgb(13, 13, 13);stroke:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .edge-thickness-normal{stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .edge-thickness-thick{stroke-width:3.5px;}#chatgpt-mermaid-\_r_r1\_ .edge-pattern-solid{stroke-dasharray:0;}#chatgpt-mermaid-\_r_r1\_ .edge-thickness-invisible{stroke-width:0;fill:none;}#chatgpt-mermaid-\_r_r1\_ .edge-pattern-dashed{stroke-dasharray:3;}#chatgpt-mermaid-\_r_r1\_ .edge-pattern-dotted{stroke-dasharray:2;}#chatgpt-mermaid-\_r_r1\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_r1\_ .marker.cross{stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_r1\_ svg{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:16px;}#chatgpt-mermaid-\_r_r1\_ p{margin:0;}#chatgpt-mermaid-\_r_r1\_ .label{font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .cluster-label text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .cluster-label span{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .cluster-label span p{background-color:transparent;}#chatgpt-mermaid-\_r_r1\_ .label text,#chatgpt-mermaid-\_r_r1\_ span{fill:rgb(13, 13, 13);color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .node rect,#chatgpt-mermaid-\_r_r1\_ .node circle,#chatgpt-mermaid-\_r_r1\_ .node ellipse,#chatgpt-mermaid-\_r_r1\_ .node polygon,#chatgpt-mermaid-\_r_r1\_ .node path{fill:rgb(222, 234, 251);stroke:rgb(83, 154, 248);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .rough-node .label text,#chatgpt-mermaid-\_r_r1\_ .node .label text,#chatgpt-mermaid-\_r_r1\_ .image-shape .label,#chatgpt-mermaid-\_r_r1\_ .icon-shape .label{text-anchor:middle;}#chatgpt-mermaid-\_r_r1\_ .node .katex path{fill:#000;stroke:#000;stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .rough-node .label,#chatgpt-mermaid-\_r_r1\_ .node .label,#chatgpt-mermaid-\_r_r1\_ .image-shape .label,#chatgpt-mermaid-\_r_r1\_ .icon-shape .label{text-align:center;}#chatgpt-mermaid-\_r_r1\_ .node.clickable{cursor:pointer;}#chatgpt-mermaid-\_r_r1\_ .root .anchor path{fill:rgb(143, 143, 143)!important;stroke-width:0;stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_r1\_ .arrowheadPath{fill:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_r1\_ .edgePath .path{stroke:rgb(143, 143, 143);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .flowchart-link{stroke:rgb(143, 143, 143);fill:none;}#chatgpt-mermaid-\_r_r1\_ .edgeLabel{background-color:rgb(252, 252, 252);text-align:center;}#chatgpt-mermaid-\_r_r1\_ .edgeLabel p{background-color:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_r1\_ .edgeLabel rect{opacity:0.5;background-color:rgb(252, 252, 252);fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_r1\_ .labelBkg{background-color:rgba(252, 252, 252, 0.5);}#chatgpt-mermaid-\_r_r1\_ .cluster rect{fill:rgb(243, 243, 243);stroke:rgba(0, 0, 0, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .cluster text{fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ .cluster span{color:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ div.mermaidTooltip{position:absolute;text-align:center;max-width:200px;padding:2px;font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";font-size:12px;background:rgb(243, 243, 243);border:1px solid rgba(0, 0, 0, 0.1);border-radius:2px;pointer-events:none;z-index:100;}#chatgpt-mermaid-\_r_r1\_ .flowchartTitleText{text-anchor:middle;font-size:18px;fill:rgb(13, 13, 13);}#chatgpt-mermaid-\_r_r1\_ rect.text{fill:none;stroke-width:0;}#chatgpt-mermaid-\_r_r1\_ .icon-shape,#chatgpt-mermaid-\_r_r1\_ .image-shape{background-color:rgb(252, 252, 252);text-align:center;}#chatgpt-mermaid-\_r_r1\_ .icon-shape p,#chatgpt-mermaid-\_r_r1\_ .image-shape p{background-color:rgb(252, 252, 252);padding:2px;}#chatgpt-mermaid-\_r_r1\_ .icon-shape .label rect,#chatgpt-mermaid-\_r_r1\_ .image-shape .label rect{opacity:0.5;background-color:rgb(252, 252, 252);fill:rgb(252, 252, 252);}#chatgpt-mermaid-\_r_r1\_ .label-icon{display:inline-block;height:1em;overflow:visible;vertical-align:-0.125em;}#chatgpt-mermaid-\_r_r1\_ .node .label-icon path{fill:currentColor;stroke:revert;stroke-width:revert;}#chatgpt-mermaid-\_r_r1\_ .node .neo-node{stroke:rgb(83, 154, 248);}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node rect,#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].cluster rect,#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node polygon{stroke:url(#chatgpt-mermaid-\_r_r1\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].swimlane.cluster rect{filter:none;}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node path{stroke:url(#chatgpt-mermaid-\_r_r1\_-gradient);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node .outer-path{filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node .neo-line path{stroke:rgb(83, 154, 248);filter:none;}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node circle{stroke:url(#chatgpt-mermaid-\_r_r1\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].node circle .state-start{fill:#000000;}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].icon-shape .icon{fill:url(#chatgpt-mermaid-\_r_r1\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_r1\_ [data-look="neo"].icon-shape .icon-neo path{stroke:url(#chatgpt-mermaid-\_r_r1\_-gradient);filter:drop-shadow( 1px 2px 2px rgba(185,185,185,1));}#chatgpt-mermaid-\_r_r1\_ .node text{font-size:14px;font-weight:600;letter-spacing:normal;fill:rgb(0, 79, 153);}#chatgpt-mermaid-\_r_r1\_ .edgeLabels text{font-size:13px;font-weight:600;letter-spacing:-0.08px;fill:rgb(0, 79, 153);}#chatgpt-mermaid-\_r_r1\_ .node tspan[font-weight="normal"],#chatgpt-mermaid-\_r_r1\_ .edgeLabels tspan[font-weight="normal"]{font-weight:600;}#chatgpt-mermaid-\_r_r1\_ .edgeLabel .label rect{opacity:1;rx:13px;ry:13px;fill:rgb(245, 250, 255);stroke:rgb(206, 219, 229);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .node rect,#chatgpt-mermaid-\_r_r1\_ .node circle,#chatgpt-mermaid-\_r_r1\_ .node ellipse,#chatgpt-mermaid-\_r_r1\_ .node polygon,#chatgpt-mermaid-\_r_r1\_ .node path{fill:rgb(229, 243, 255);stroke:rgba(0, 0, 0, 0.1);stroke-width:1px;}#chatgpt-mermaid-\_r_r1\_ .node rect{rx:16px;ry:16px;}#chatgpt-mermaid-\_r_r1\_ .mermaid-decision .label-container{fill:rgb(245, 250, 255);stroke:rgb(206, 219, 229);stroke-dasharray:2,2;}#chatgpt-mermaid-\_r_r1\_ .edgePaths .flowchart-link{stroke:rgb(143, 143, 143);stroke-width:1px;stroke-linecap:round;stroke-linejoin:round;}#chatgpt-mermaid-\_r_r1\_ .marker{fill:rgb(143, 143, 143);stroke:rgb(143, 143, 143);}#chatgpt-mermaid-\_r_r1\_ :root{--mermaid-font-family:-apple-system-body,ui-sans-serif,-apple-system,system-ui,"Segoe UI",Helvetica,"Apple Color Emoji",Arial,sans-serif,"Segoe UI Emoji","Segoe UI Symbol";}Docker EnvironmentVue Static FrontendGo HTTP APIGo WebSocketRedisPostgreSQLMinIOUsers / BrowsersNginx / Caddy

Các container:

```
quiz-platform/
├── frontend
├── backend
├── postgres
├── redis
├── minio
└── nginx
```

Giai đoạn đầu có thể chạy HTTP API và WebSocket chung một Go application, chỉ tách endpoint và handler. Không cần hai backend container riêng nếu chưa có lý do về tải hoặc vận hành.

## **13. Những tính năng mở rộng đáng cân nhắc**

[Quiz Generator](https://images.openai.com/static-rsc-4/HqmdoqiWEXxULfeXNZpx6nVqzRjb2WiO8fbFCtgGNJjsS-keEX0Jq29dIthqhH_LwxCLtDSKW-qMlXjySsUTPAU2lnc1_bj9zmkUPSNjNSlhTDg_dD-wU0dS0QbYLTSssW4bNIZ_K3KuhpG1iZ8PSpYjYhQK-OErMAPX2Cx67eE?purpose=inline)

**AI Quiz Generator**

Tự động tạo câu hỏi từ PDF, DOCX, URL hoặc nội dung nhập vào. Cho phép người dùng duyệt và chỉnh sửa trước khi xuất bản.

[GeoWrecked, Geography Trivia, Played Globally · GeoWrecked](https://images.openai.com/static-rsc-4/zB3dgkP1CGRWCnrdaxbGMUGE0RlQGX2RPIItHVY1ygAoBhZIuD5gGZ8rQULMxjMDgp14Uj6jWWz9deN0NyuUk9RCzjOwOXRMCuY3VHezIrdxxwUM_x_yep2PAgPwh4KzNXjnAZaJpMtxXMG4EFHQOWw43j3A-7fGDH5Gr4hfKjE?purpose=inline)

**Gamification System**

Hệ thống huy hiệu, cấp độ, nhiệm vụ hàng ngày, thành tích và phần thưởng.

[Quizify: Build Quizzes, Forms & Surveys Effortlessly](https://images.openai.com/static-rsc-4/ydKp5Ktwx-G2c-_7TbbL1ryxiBCUOciRE7lOaNdVujZW220JQPyBrRWd2cNCMVDsKCnT167JhbHP6uy0q5b7PsPTcl3zhc4s-YTmPiRHO69VCGBcpQ7Fstc38vlz3vti0Jv0it4a6cDAk1f62QQy8p-ZnfxTzr86WInhmN9fbIM?purpose=inline)

**Advanced Analytics**

Phân tích tỷ lệ trả lời đúng, thời gian phản hồi, mức độ khó và hiệu suất từng người chơi.

[Turn presentations into interactive experiences with lecture mode](https://images.openai.com/static-rsc-4/F9AmgOE6c7Zpzn3fDpO5e91iVbw0Ge0Oh5VXSONtuakA4LUMrRe7pQyxBSCa4j0e671slDQGSSoF8tHbHixw0DzUiUmHeed80tfDTY6w8Bir36uTaKJLdt87YsZWs600eZvSVS8s2_2hdnkHKMCbpUOFHdBUvA9novo3AaOI0Ws?purpose=inline)

**Education / Classroom Mode**

Giáo viên tạo lớp, giao Quiz, theo dõi tiến độ và đánh giá kết quả học tập.

[Kahoot! One for streamers | Grow and engage your online community](https://images.openai.com/static-rsc-4/k6ANGrrMnC2rmG9N6JTRka6mYEBuOCfsTdcK6E7Bvs2R0qrt5Pn5inDeSLIUCkDiO3D6QwM-U9rxb4W-EUkNEx_JMskEMYsFtdk06BUu5Srnn6oo-cP-siY_2d6uCb8aMXh6i651IVV_Ea0KlfoOsC93OzwGazQBDcfgPkSJKpc?purpose=inline)

**Streaming Mode**

Host tổ chức Quiz cho khán giả, kết hợp livestream và bình chọn trực tiếp.

## **14. Các quyết định kiến trúc cần chốt trước khi code**

Tôi đề xuất những lựa chọn mặc định sau:

| Hạng mục               | Quyết định                 |
| ---------------------- | -------------------------- |
| Backend architecture   | Modular Monolith           |
| Frontend               | Vue 3 + TypeScript         |
| Backend language       | Go                         |
| Database               | PostgreSQL                 |
| Cache / Realtime state | Redis                      |
| Communication          | REST + WebSocket           |
| Question system        | Registry + Strategy        |
| Game system            | Game Mode Plugin/Strategy  |
| Scoring                | Independent Scoring Engine |
| File storage           | S3-compatible              |
| Deployment             | Docker Compose             |
| API format             | JSON + OpenAPI             |

### **15. Những câu hỏi cần xác định cho bản thiết kế chính thức**

Có 3 quyết định ảnh hưởng lớn đến toàn bộ hệ thống.

**1. Đối tượng sử dụng chính**

Đại chúng – giải trí, đố vui, thi đấu

Giáo dục – học sinh, sinh viên, giáo viên

Doanh nghiệp – đào tạo, đánh giá nhân viên

Kết hợp giải trí và giáo dục

**2. Cách tham gia**

Cả tài khoản và Guest (tham gia bằng mã phòng)

Bắt buộc có tài khoản

Ưu tiên Guest, tài khoản không bắt buộc

**3. Mô hình triển khai**

Public Platform – mọi người có thể đăng ký

Private – sử dụng cá nhân hoặc nhóm riêng

SaaS – nhiều tổ chức, nhiều tenant

**4. Phạm vi phát triển ưu tiên**

Phát triển đầy đủ tất cả nhóm chơi

Ưu tiên Multiplayer và Competitive

Ưu tiên Interactive Quiz và Question Types

Ưu tiên Solo và Game-based Quiz

Xác nhận định hướng

**Đề xuất cuối cùng:** Xây dựng sản phẩm xoay quanh ba lõi `Question Engine`, `Game Engine` và `Realtime Session Engine`. Đây là nền tảng để sau này bổ sung hàng chục kiểu chơi mà không phải viết lại kiến trúc backend hoặc frontend.
