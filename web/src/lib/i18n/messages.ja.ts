import type { MessageKey } from "./messages.zh-Hans";

export const messages = {
  "app.name": "ReChat",
  "app.controlCenter": "Web コンソール",
  "app.overlay": "コメントオーバーレイ",
  "app.loading": "設定を読み込み中…",
  "app.loadFailed": "設定を読み込めませんでした",
  "app.loadFailedHint":
    "プログラムが起動していることを確認して、ページを再読み込みしてください。",
  "app.unsaved": "未保存",
  "app.save": "保存",
  "app.openOverlay": "コメントオーバーレイを開く",
  "app.retry": "再試行",
  "app.dismiss": "通知を閉じる",
  "app.onlineSources": "{count} 個のプラットフォームに接続済み",
  "app.noOnlineSources": "接続中のプラットフォームはありません",
  "app.restartRequired":
    "一部の設定を保存しました。プログラムを再起動すると反映されます。",
  "app.footerTagline": "ReChat · ライブ配信のコメントをまとめて再配信",
  "app.footerGitHub": "GitHub",
  "app.footerLicense": "MIT ライセンス",
  "app.footerVersion": "バージョン {version}",

  "banner.updateAvailable": "新しいバージョン v{version} が公開されています。",
  "banner.updateDownload": "ここをクリックしてダウンロードページへ",
  "banner.kuaishouRiskControlTitle": "Kuaishou の直結ができません",
  "banner.kuaishouRiskControlHint":
    "ログインの有効期限が切れているか、ネットワークがプラットフォーム側で制限されている可能性があります。再ログインするか、ネットワークを切り替えるか、配信コンパニオンや転送サービスをご利用ください。",

  "api.requestFailed": "リクエストに失敗しました（{status}）",

  "tab.overview": "概要",
  "tab.platforms": "配信プラットフォーム",
  "tab.styles": "メッセージスタイル",
  "tab.output": "表示と連携",
  "tab.settings": "設定",

  "theme.auto": "自動",
  "theme.light": "ライト",
  "theme.dark": "ダーク",

  "common.save": "保存",
  "common.cancel": "キャンセル",
  "common.close": "閉じる",
  "common.delete": "削除",
  "common.edit": "編集",
  "common.dragRule": "ドラッグで並べ替え",
  "common.dragRuleAria": "{name} をドラッグして順序を変更",
  "common.ruleOrderEdit": "クリックで順序を変更",
  "common.ruleOrderEditAria": "{name} の順序を変更",
  "common.ruleOrderInputAria": "{name} の新しい位置を入力",
  "common.ruleOrderHint":
    "上から順に照合し、一致した時点で終了します。番号をクリックしても順序を変更できます。",
  "common.searchStyles": "スタイルを検索",
  "common.noMatchingStyles": "一致するスタイルはありません",
  "common.enabled": "オン",
  "common.loading": "読み込み中…",
  "common.unknown": "不明",
  "duration.days": "{days} 日 {hours} 時間",
  "duration.hours": "{hours} 時間 {minutes} 分",
  "duration.minutes": "{minutes} 分 {seconds} 秒",
  "duration.seconds": "{seconds} 秒",
  "common.login": "ログイン",
  "common.relogin": "再ログイン",
  "common.loggedIn": "ログイン済み",
  "common.loggedOut": "未ログイン",
  "common.secretConfigured": "設定済みです。新しい値で置き換えられます",
  "common.clearSecret": "設定済みの値を削除",
  "common.restartSource": "再接続",
  "common.closeDialog": "ダイアログを閉じる",

  "platform.bilibili": "Bilibili",
  "platform.kuaishou": "Kuaishou",
  "platform.acfun": "AcFun",
  "platform.youtube": "YouTube",
  "platform.twitch": "Twitch",
  "platform.demo": "デモデータ",
  "kind.message": "コメント",
  "kind.paid_top": "有料ピン留め",
  "kind.gift": "ギフト",
  "kind.interaction": "リアクション",
  "kind.membership": "メンバーシップ",
  "kind.enter": "入室・在席",

  "status.disabled": "オフ",
  "status.connecting": "接続中",
  "status.online": "接続済み",
  "status.retrying": "再接続を待機中",
  "status.error": "接続に失敗",
  "status.stopped": "停止済み",
  "status.warning": "異常あり",
  "status.lastEvent": "最新メッセージ {time}",
  "status.lastError": "最新のエラー",
  "method.bilibili.web": "配信ルームに直接接続",
  "method.bilibili.official": "公式の配信者コード",
  "method.demo.demo": "デモデータ",
  "method.kuaishou.web": "配信ルームに直接接続",
  "method.kuaishou.companion": "配信コンパニオン",
  "method.kuaishou.relay": "転送サービス",
  "method.acfun.anonymous": "匿名で接続",
  "method.acfun.login": "ログインして接続",
  "method.youtube.official": "公式 API",
  "method.youtube.web": "Web ページ方式",
  "method.twitch.eventsub": "EventSub",
  "method.twitch.irc": "IRC",

  "overview.title": "概要",
  "overview.description":
    "プラットフォームの接続、メッセージスタイル、表示と連携の状態を 1 ページで確認できます。",
  "overview.systemTitle": "システム概要",
  "overview.systemDescription":
    "プラットフォーム、スタイル、転送サービスの現在の状態です。",
  "overview.platformsTitle": "配信プラットフォーム",
  "overview.stylesTitle": "メッセージスタイル",
  "overview.stylesKindCount": "{count} 件",
  "overview.stylesLoading": "スタイルを集計中…",
  "overview.stylesFailed": "スタイル数を読み込めませんでした",
  "overview.consumersTitle": "表示と連携",
  "overview.sponsorTitle": "スポンサーとプロモーション",
  "overview.sponsorDescription":
    "スポンサーの皆様に感謝します。一覧はランク別に表示され、同じランク内は名前のアルファベット順です。",
  "overview.sponsorLoading": "スポンサー一覧を読み込み中…",
  "overview.sponsorFailed":
    "スポンサー一覧を読み込めませんでした。しばらくしてから再試行してください。",
  "overview.sponsorEmpty": "スポンサーはまだいません。",
  "overview.tierDiamond": "ダイヤモンドスポンサー",
  "overview.tierPlatinum": "プラチナスポンサー",
  "overview.tierGold": "ゴールドスポンサー",
  "overview.tierCount": "{count} 名",
  "overview.supportMessage": "開発者を支援して、一緒に歩んでいきましょう。",
  "overview.supportAfdian": "Afdian",
  "overview.supportPatreon": "Patreon",

  "input.title": "配信プラットフォーム",
  "input.description":
    "プラットフォームと接続方式を選び、ルーム情報を入力して保存します。各プラットフォームで使える方式は 1 つだけです。",
  "input.bilibili.title": "Bilibili ライブ",
  "input.bilibili.description":
    "Bilibili のコメント、ギフト、在席中の視聴者を受信します。",
  "input.bilibili.method": "接続方式",
  "input.bilibili.methodWeb": "配信ルームに直接接続",
  "input.bilibili.methodWebHint":
    "配信ルーム番号を入力します。不安定ですが、より多くのメッセージを取得できます",
  "input.bilibili.methodOfficial": "公式の配信者コード",
  "input.bilibili.methodOfficialHint": "配信者のコードで接続します",
  "input.bilibili.roomId": "配信ルーム番号",
  "input.bilibili.roomIdHint": "配信ルーム番号またはリンクを入力できます。",
  "input.bilibili.identityCode": "配信者コード",
  "input.bilibili.identityCodeHint":
    "ライブ配信のオープンプラットフォームで取得し、公式の配信者コードでのみ使用します。",
  "input.bilibili.signUrl": "配信者コードの署名サービス",
  "input.bilibili.signUrlHint":
    "配信者コードはこのサービスに送信されます。信頼できるアドレスを入力してください。",
  "input.bilibili.appId": "オープンプラットフォームのアプリ ID",
  "input.bilibili.appIdCreditPrefix":
    "デフォルトのアプリ ID と署名サービスの提供元：",
  "input.bilibili.appIdCreditProject": "copyliu/bililive_dm",
  "input.bilibili.appIdCreditSuffix":
    "。このプロジェクトの接続情報に感謝します。",
  "input.bilibili.noticeOfficial":
    "公式の配信者コードはより安定していますが、オンライン人数、フォロー、シェアのイベントは取得できず、入室メッセージも速度制限されます。",
  "input.bilibili.noticeWeb":
    "配信ルームへの直接接続は内部インターフェースに依存するため、安定性は実際の動作次第です。",
  "input.bilibili.roomPlaceholder": "ルーム番号または配信ルームのリンク",
  "input.bilibili.identityPlaceholder": "配信者コードを入力",
  "input.kuaishou.title": "Kuaishou ライブ",
  "input.kuaishou.description":
    "Kuaishou の配信ルームのメッセージを受信します。配信コンパニオンや他のツールからの転送も読み取れます。",
  "input.kuaishou.method": "接続方式",
  "input.kuaishou.methodWeb": "配信ルームに直接接続",
  "input.kuaishou.methodWebHint": "配信ルームのメッセージを直接受信します",
  "input.kuaishou.methodCompanion": "配信コンパニオン",
  "input.kuaishou.methodCompanionHint":
    "配信コンパニオンのメッセージを読み取ります",
  "input.kuaishou.methodRelay": "転送サービス",
  "input.kuaishou.methodRelayHint":
    "他のツールが転送したメッセージを受信します",
  "input.kuaishou.connectionStatus": "接続状態",
  "input.kuaishou.room": "配信ルームのアドレスまたは Kuaishou ID",
  "input.kuaishou.roomHint":
    "配信リンク、共有用の短縮リンク、Kuaishou ID のいずれでもかまいません。",
  "input.kuaishou.relayUrl": "転送サービスのアドレス",
  "input.kuaishou.relayUrlHint": "ws:// と wss:// に対応しています。",
  "input.kuaishou.relayToken": "アクセストークン",
  "input.kuaishou.relayTokenHint":
    "サービスが認証を求める場合に入力し、それ以外は空欄にします。",
  "input.kuaishou.openCompanion": "配信コンパニオンを開く",
  "input.kuaishou.noticeCompanion":
    "インジェクション方式では、このアプリから配信コンパニオンを起動する必要があります。接続後は新しいメッセージだけを読み取り、インジェクション方式ではファンクラブ加入のイベントを取得できません。配信コンパニオンはオンライン人数を取得できません。",
  "input.kuaishou.noticeWeb":
    "配信ルームへの直接接続は内部インターフェースに依存し、アカウント制限を受ける可能性があり、フォローや一部の身分イベントも取得できません。安定性は実際の動作次第です。",
  "input.kuaishou.noticeRelay":
    "転送サービスで表示できるメッセージは転送プログラム次第です。",
  "input.kuaishou.saveBeforeOpen": "先に保存してから開く",
  "input.kuaishou.companionExecutable": "配信コンパニオンのパス",
  "input.kuaishou.companionExecutableHint":
    "空欄の場合は自動で検索します。kwailive.exe の完全なパスを入力することもできます。",
  "input.kuaishou.companionExecutablePlaceholder": "空欄で自動検索",
  "input.kuaishou.inject": "インジェクション方式を使用",
  "input.kuaishou.injectHint":
    "オンにすると配信コンパニオンを完全に終了してから開き直す必要があります。オフの場合はコンパニオンのログを読み取ります。インジェクションはプラットフォームに検出される可能性があるため、リスクを自分で判断してください。",
  "input.kuaishou.roomPlaceholder": "配信ルームのリンクまたは Kuaishou ID",
  "input.kuaishou.relayPlaceholder": "ws://127.0.0.1:8888",
  "input.youtube.title": "YouTube ライブ",
  "input.acfun.title": "AcFun ライブ",
  "input.acfun.description":
    "AcFun のライブ配信のコメント、ギフト、入室を受け取ります。",
  "input.acfun.method": "接続方法",
  "input.acfun.methodAnonymous": "匿名で接続",
  "input.acfun.methodAnonymousHint": "アカウント不要",
  "input.acfun.methodLogin": "ログインして接続",
  "input.acfun.methodLoginHint": "ログイン済みのアカウントで接続",
  "input.acfun.room": "配信ルームのリンクまたはルーム番号",
  "input.acfun.roomHint": "配信ルームのリンクまたはルーム番号を使えます。",
  "input.acfun.roomPlaceholder": "ルームのリンクまたはルーム番号",
  "input.acfun.noticeAnonymous":
    "匿名で接続する方式は内部インターフェースに依存するため、安定性は実際の動作次第です。",
  "input.acfun.noticeLogin":
    "ログインして接続する方式も同じインターフェースに依存します。匿名で接続できないときに切り替えてください。",
  "input.youtube.description":
    "YouTube ライブのチャット、Super Chat、メンバーシップのメッセージを受信します。",
  "input.youtube.method": "接続方式",
  "input.youtube.methodOfficial": "公式 API",
  "input.youtube.methodOfficialHint": "API キーでチャットを読み取ります",
  "input.youtube.methodWeb": "Web ページ方式",
  "input.youtube.methodWebHint":
    "API キーなしで Web ページのチャットを読み取ります",
  "input.youtube.target": "配信ルームまたは動画のアドレス",
  "input.youtube.targetHint":
    "公式 API は動画、チャンネルのリンク、@名前に対応しています。チャンネル検索は毎日の検索枠を消費します。Web ページ方式は動画リンクのみに対応しています。",
  "input.youtube.targetPlaceholder": "動画、チャンネルのリンク、@名前",
  "input.youtube.apiKey": "API キー",
  "input.youtube.apiKeyHint":
    "Google Cloud で YouTube Data API v3 のキーを作成します。",
  "input.youtube.pollInterval": "読み取り間隔（ミリ秒）",
  "input.youtube.pollIntervalHint":
    "1000–60000。短いほど早く反映されますが、公式 API は毎日の割り当てを早く使い切ります。",
  "input.youtube.noticeOfficial":
    "公式 API は API キーが必要で、1 回の読み取りで 5 単位、1 日の既定値は 10000 です。残りの割り当ては確認できず、公開チャットのみ取得できます。メンバー限定チャットには対応していません。",
  "input.youtube.noticeWeb":
    "Web ページ方式はキー不要ですが内部インターフェースに依存するため、安定性は実際の動作次第で、オンライン人数も取得できません。",
  "input.twitch.title": "Twitch ライブ",
  "input.twitch.description":
    "Twitch のチャット、サブスクリプション、Bits、チャンネルポイントを受信します。",
  "input.twitch.method": "接続方式",
  "input.twitch.methodEventSub": "EventSub",
  "input.twitch.methodEventSubHint":
    "公式のリアルタイムイベントで、より多くのメッセージを取得できます",
  "input.twitch.methodIRCHint":
    "IRC ストリームを読み取ります。チャット権限が必要です",
  "input.twitch.methodIRC": "IRC",
  "input.twitch.channel": "チャンネル",
  "input.twitch.channelHint":
    "チャンネル名、リンク、数値の ID のいずれでもかまいません。",
  "input.twitch.channelPlaceholder": "チャンネル名またはチャンネルのアドレス",
  "input.twitch.accessToken": "アクセストークン",
  "input.twitch.accessTokenHintEventSub":
    "user:read:chat 権限が必要です。サブスクリプション、Bits、フォロー、チャンネルポイントにはそれぞれ対応する権限も必要です。Twitch の開発者コンソールでアプリを作成すると取得できます。",
  "input.twitch.accessTokenHintIRC":
    "chat:read 権限が必要です。Twitch の開発者コンソールでアプリを作成すると取得できます。",
  "input.twitch.renewalTitle": "自動更新（任意）",
  "input.twitch.renewalHint":
    "IRC はチャンネルとアクセストークンだけで接続できます。アプリ情報とリフレッシュトークンを追加すると、期限切れ後に自動で更新されます。",
  "input.twitch.clientId": "アプリの Client ID",
  "input.twitch.clientIdHint":
    "EventSub では必須です。Twitch の開発者コンソールでアプリを作成すると取得できます。",
  "input.twitch.clientIdOptionalHint":
    "IRC では空欄でもかまいません。入力するとリフレッシュトークンと組み合わせて自動更新できます。",
  "input.twitch.clientSecret": "アプリの Client Secret",
  "input.twitch.clientSecretHint":
    "トークンの期限切れ後の更新に使い、このコンピューターにのみ保存されます。",
  "input.twitch.refreshToken": "リフレッシュトークン",
  "input.twitch.refreshTokenHint":
    "任意です。Client ID と Client Secret と組み合わせて自動更新できます。",
  "input.twitch.noticeEventSub":
    "より新しい EventSub 方式を推奨します。自分が認可したチャンネルの購読は EventSub の購読上限を消費しませんが、オンライン人数は取得できません。",
  "input.twitch.noticeIRC":
    "IRC ではフォロー、チャンネルポイント、オンライン人数を取得できません。",

  "middleware.title": "メッセージスタイル",
  "middleware.description":
    "ギフト、メンバーシップ、リアクションが初めて現れると自動で名前と色が付き、いつでも変更できます。",
  "middleware.settingsTitle": "メッセージ処理",
  "middleware.settingsDescription":
    "並べ替え前の待ち時間と、最近のメッセージを保持する件数を設定します。",
  "middleware.reorderWindow": "メッセージの並べ替え待ち（ミリ秒）",
  "middleware.reorderWindowHint":
    "複数プラットフォームのメッセージが同時に届くときは、少し待ってから並べ替えると安定しますが、その分だけ遅延します。",
  "middleware.history": "保持件数",
  "middleware.historyHint": "最近のメッセージを何件保存するかです。",
  "middleware.mappingTitle": "メッセージスタイル",
  "middleware.mappingDescription":
    "プラットフォームとメッセージ種別ごとに、個別の名前と色を設定できます。",
  "middleware.mappingSearch": "名前を検索",
  "middleware.mappingName": "表示名",
  "middleware.mappingColor": "色",
  "middleware.mappingTemplate": "メッセージテンプレート",
  "middleware.mappingTemplateHint":
    "使用できる変数：{user}、{item}、{count}、{amount}、{currency}、{content}、{role}、{action}。",
  "middleware.mappingDebugTitle": "内部情報",
  "middleware.mappingDebugHint":
    "問題を報告するときは、これらの元の ID を添えてください。",
  "middleware.mappingAuto": "自動生成",
  "middleware.mappingBuiltin": "組み込み",
  "middleware.mappingEditTitle": "メッセージスタイルを編集",
  "middleware.mappingEmpty":
    "スタイルはまだありません。該当するメッセージを受信すると自動で生成されます。",
  "middleware.mappingEmptyFiltered":
    "絞り込み条件に一致するスタイルは見つかりませんでした。",
  "middleware.mappingUpdated": "メッセージスタイルを保存しました",
  "middleware.mappingDeleted":
    "スタイルを削除しました。同じ種類のメッセージが届くと再生成されます。",
  "middleware.mappingDeleteTitle": "このスタイルを削除しますか？",
  "middleware.mappingDeleteDescription":
    "削除後、同じ種類のメッセージが再び現れると自動で名前と色が付きます。",
  "middleware.mappingNamePlaceholder": "例：Bilibili · ギフト · ハート",
  "middleware.mappingTemplatePlaceholder":
    "{user} が {item} を {count} 個送りました",
  "middleware.mappingNote": "以降に受信するメッセージにのみ反映されます。",
  "middleware.mappingPrev": "前のページ",
  "middleware.mappingNext": "次のページ",
  "middleware.mappingPage": "{page} ページ",
  "middleware.mappingShowing": "{from}–{to} 件目、全 {total} 件",
  "middleware.mappingLoadFailed": "メッセージスタイルを読み込めませんでした",
  "middleware.mappingSaveFailed": "メッセージスタイルを保存できませんでした",
  "middleware.mappingDeleteFailed": "メッセージスタイルを削除できませんでした",
  "middleware.mappingColorHex": "16 進数の色",
  "middleware.mappingColorHint":
    "色見本をクリックするか、#RRGGBB を入力します。",
  "middleware.mappingDeleteConfirm": "削除する",
  "middleware.mappingFilterAllPlatforms": "すべてのプラットフォーム",
  "middleware.mappingFilterAllKinds": "すべての種類",
  "middleware.mappingSearchButton": "検索",
  "middleware.mappingRefresh": "スタイルを更新",
  "middleware.mappingEditorHint":
    "名前はメッセージの横に表示され、色は名前とイベントのマークに使われます。",
  "middleware.mappingSelect": "{name} を選択",
  "middleware.batchSelectAll": "すべて選択",
  "middleware.batchSelectAllHint":
    "現在の検索と絞り込み条件に一致するすべてのスタイルを選択します。",
  "middleware.batchClearSelection": "選択を解除",
  "middleware.batchSelected": "{count} 件を選択中",
  "middleware.batchRename": "名前を変更",
  "middleware.batchColor": "色を変更",
  "middleware.batchDelete": "削除",
  "middleware.batchRenameTitle": "名前を一括変更",
  "middleware.batchRenameDescription":
    "選択した {count} 件のスタイルをすべてこの表示名に変更します。",
  "middleware.batchRenameHint": "メッセージテンプレートと色は変わりません。",
  "middleware.batchColorTitle": "色を一括変更",
  "middleware.batchColorDescription":
    "選択した {count} 件のスタイルをすべてこの色に変更します。",
  "middleware.batchColorHint": "表示名とメッセージテンプレートは変わりません。",
  "middleware.batchDeleteTitle": "選択したスタイルを削除しますか？",
  "middleware.batchDeleteDescription":
    "選択した {count} 件のスタイルを削除します。削除後、同じ種類のメッセージが再び現れると自動で名前と色が付きます。カスタムの名前と色は残りません。",
  "middleware.batchRenamed": "{count} 件のスタイルの名前を変更しました",
  "middleware.batchRecolored": "{count} 件のスタイルの色を変更しました",
  "middleware.batchDeleted":
    "{count} 件のスタイルを削除しました。同じ種類のメッセージが届くと再生成されます。",
  "middleware.batchUpdateFailed": "{count} 件のスタイルを変更できませんでした",
  "middleware.batchDeleteFailed": "{count} 件のスタイルを削除できませんでした",
  "middleware.batchSelectFailed":
    "現在の絞り込み条件のスタイルをすべて選択できませんでした。もう一度お試しください",
  "middleware.loadingMappings": "メッセージスタイルを読み込み中…",
  "middleware.queueTitle": "すべてのメッセージキューを消去",
  "middleware.queueHint":
    "中間層とコメントオーバーレイの履歴、送信待ちの Webhook メッセージとコヨーテ操作、オンラインリスト、プラットフォームのオンライン数をすぐに消します。送信中のリクエストは中断されず、新しいメッセージは引き続き表示されます。",
  "middleware.queueClear": "消去",
  "middleware.queueClearFailed":
    "すべてのメッセージキューを消去できませんでした",
  "middleware.queueCleared": "すべてのメッセージキューを消去しました",
  "middleware.emptyHistoryNote":
    "既定では再起動すると履歴メッセージは消去されますが、スタイルは保持されます。",

  "rule.enabled": "ルールを有効にする",
  "rule.saveHint": "保存すると反映されます。",
  "rule.name": "ルール名",
  "rule.namePlaceholder": "例：艦長のギフトを受け取ったときに実行",
  "rule.platform": "プラットフォーム",
  "rule.platformHint": "複数選択できます",
  "rule.platformRequired": "プラットフォームを 1 つ以上選択してください。",
  "rule.platformAny": "すべてのプラットフォーム",
  "rule.kind": "メッセージの種類",
  "rule.kindHint": "1 つだけ選択",
  "rule.kindRequired": "メッセージの種類を 1 つ選択してください。",
  "rule.kindAny": "すべての種類",
  "rule.mapping": "スタイル指定",
  "rule.mappingAny": "スタイルを問わない",
  "rule.mappingHint":
    "表示名で照合し、同じ名前はまとめて対象になります。空欄の場合はすべて対象です。",
  "rule.mappingSummary": "スタイル：{name}",
  "rule.mappingEmpty": "選択できるスタイルがありません",
  "rule.contentRegex": "内容の正規表現",
  "rule.contentRegexPlaceholder": "例：抽選|参加",
  "rule.messageRegexHint": "必須です。内容が一致した場合のみ実行します。",
  "rule.paidTopRegexHint": "任意です。空欄の場合は内容を問いません。",
  "rule.regexRequired": "コメントの正規表現を入力してください。",
  "rule.regexInvalid": "正規表現の形式が正しくありません。確認してください。",
  "rule.amount": "金額の範囲（元、0 は無制限）",
  "rule.minAmount": "最低金額",
  "rule.maxAmount": "最高金額",
  "rule.amountRange": "{min}–{max} 元",
  "rule.amountMinOnly": "≥ {min} 元",
  "rule.amountMaxOnly": "≤ {max} 元",
  "rule.amountAny": "金額を問わない",
  "rule.resetAfter": "自動復帰（ミリ秒）",
  "rule.resetAfterHint": "0 の場合は復帰しません。",
  "rule.resetAfterInvalid": "自動復帰は 0～{max} ミリ秒で指定してください。",
  "rule.resetValue": "復帰値",
  "rule.resetValueDisabledHint": "復帰時間が 0 のときは復帰値を送信しません。",
  "rule.resetValueShort": "{ms} ミリ秒後に復帰",

  "consumers.title": "表示と連携",
  "consumers.description":
    "ライブ配信のメッセージをコメントオーバーレイに表示し、VRChat や VTube Studio を操作し、コヨーテを制御し、自分のサービスに送信できます。同時に有効にできます。",
  "consumers.web.title": "Web コメント",
  "consumers.web.themeTitle": "コメントオーバーレイのテーマ",
  "consumers.web.themeHint":
    "自動：コメントオーバーレイを開くブラウザーの明暗設定に合わせます。",
  "consumers.web.description":
    "背景は透明で、メッセージは上に流れ、上部に在席中の視聴者を表示します。",
  "consumers.web.enabled": "Web コメントを有効にする",
  "consumers.web.showPresent": "在席リストを表示",
  "consumers.web.presentTtl": "在席の保持時間（秒）",
  "consumers.web.presentTtlHint":
    "設定した時間を過ぎても再び現れない視聴者は、在席リストから外れます。",
  "consumers.web.presentLimit": "在席人数",
  "consumers.web.presentLimitHint":
    "リストに残す人数の上限です。最近現れた視聴者が優先されます。",
  "consumers.web.maxMessages": "メッセージ上限",
  "consumers.web.fontSize": "文字サイズ（px）",
  "consumers.web.animation": "メッセージのアニメーション",
  "consumers.web.compact": "コンパクト表示",
  "consumers.web.linkTitle": "コメントオーバーレイのリンク",
  "consumers.web.copyLink": "リンクをコピー",
  "consumers.web.linkCopied": "コピーしました",
  "consumers.web.linkCopySuccess": "リンクをコピーしました",
  "consumers.web.linkCopyFailed":
    "コピーできませんでした。アドレスを手動で選択してコピーしてください。",
  "consumers.web.linkHideHighlight": "強調メッセージ欄を隠す",
  "consumers.web.linkHidePresent": "在席リストを隠す",
  "consumers.web.linkShowInfo": "ソフトウェア情報を表示",
  "consumers.web.linkOptionsHint":
    "上のリンクとコピー内容だけが変わり、保存はされません。",
  "consumers.web.filtersTitle": "コメントストリームの絞り込み",
  "consumers.web.filtersDescription":
    "左側のコメントストリームだけを絞り込みます。非表示にした種類でも、強調ルールに一致すれば右側には表示されます。",
  "consumers.web.filterAria": "{platform} の {kind} を表示",
  "consumers.web.maxMessagesHint":
    "コメントオーバーレイに同時に表示する最大件数です。「メッセージ処理」の「保持件数」を超えられません。",
  "consumers.web.maxMessagesTooHigh":
    "メッセージ上限は「メッセージ処理」の「保持件数」（{limit}）を超えられません。上限を下げるか、保持件数を増やしてください。",
  "consumers.web.fontSizeHint":
    "コメントオーバーレイの文字サイズを調整します。",
  "consumers.web.highlightTitle": "強調メッセージ",
  "consumers.web.highlightDescription":
    "オンにすると、左側がすべてのコメントストリーム、右側が一致したメッセージになります。右側は左側の絞り込みの影響を受けません。",
  "consumers.web.highlightEnabled": "強調メッセージ欄を表示",
  "consumers.web.highlightHistory": "保持件数",
  "consumers.web.highlightHistoryHint":
    "右側に残す一致メッセージの最大件数です。",
  "consumers.web.highlightCount": "{count} 件のルール",
  "consumers.web.highlightAdd": "強調ルールを追加",
  "consumers.web.highlightEmpty":
    "強調ルールはまだありません。追加すると、一致したメッセージが右側に残ります。",
  "consumers.web.highlightRuleDisabled": "無効",
  "consumers.web.highlightDialogNew": "強調ルールを追加",
  "consumers.web.highlightDialogEdit": "強調ルールを編集",
  "consumers.web.highlightDialogDescription":
    "一致したメッセージは右側に表示されます。左側に表示するかどうかは、コメントストリームの絞り込みで決まります。",
  "consumers.web.highlightSaveHint": "保存すると反映されます。",
  "consumers.web.highlightAdded":
    "強調ルールを追加しました。保存すると反映されます。",
  "consumers.web.highlightUpdated":
    "強調ルールを更新しました。保存すると反映されます。",
  "consumers.web.highlightRuleCopyName": "{name} のコピー",
  "consumers.web.highlightRuleCopied":
    "強調ルールをコピーしました。保存すると反映されます。",
  "consumers.web.highlightCopyAria": "{name} をコピー",
  "consumers.web.highlightDeleted":
    "強調ルールを削除しました。保存すると反映されます。",
  "consumers.web.highlightDeleteTitle": "この強調ルールを削除しますか？",
  "consumers.web.highlightDeleteDescription":
    "右側の強調欄にのみ影響し、左側のコメントとメッセージスタイルは変わりません。",
  "consumers.web.highlightEditAria": "{name} を編集",
  "consumers.web.highlightDeleteAria": "{name} を削除",
  "consumers.web.cssOverrideTitle": "カスタム CSS",
  "consumers.web.cssOverrideDescription":
    "空欄の場合は既定のスタイルを使います。入力すると Web コメントの見た目だけを変更します。",
  "consumers.web.cssOverrideHint":
    "docs/dev/overlay-css.md を参照してください。",
  "consumers.web.cssOverridePlaceholder":
    ".lr-chat-text {\n  font-size: 20px;\n}",
  "consumers.web.cssOverrideOff": "既定のスタイル",
  "consumers.web.cssOverrideOn": "カスタムスタイル",
  "consumers.web.cssOverrideUnsafe":
    "CSS に安全でない内容または未対応の内容（style/script、@import、javascript: など）が含まれています。削除してから保存してください。",
  "consumers.web.cssOverrideTooLong":
    "CSS の内容が長すぎます。短くしてから保存してください。",
  "consumers.osc.title": "VRChat 連携",
  "consumers.osc.description":
    "ライブ配信のメッセージで VRChat のアバターパラメーターを操作します。",
  "consumers.osc.enabled": "VRChat 連携を有効にする",
  "consumers.osc.host": "送信先アドレス",
  "consumers.osc.hostHint": "通常は 127.0.0.1 を入力します。",
  "consumers.osc.port": "送信先ポート",
  "consumers.osc.portHint": "VRChat の既定値は 9000 です。",
  "consumers.osc.prefix": "アドレスのプレフィックス",
  "consumers.osc.prefixHint":
    "既定値は /avatar/parameters/ で、アバターパラメーターを指します。",
  "consumers.osc.rulesTitle": "トリガールール",
  "consumers.osc.rulesDescription":
    "プラットフォーム、種類、スタイル、金額で実行するメッセージを絞り込みます。",
  "consumers.osc.defaultRuleName": "ギフトで実行",
  "consumers.osc.ruleTest": "テストを送信",
  "consumers.osc.ruleDisabled": "無効",
  "consumers.osc.sentStatus": "{count} 回送信済み",
  "consumers.osc.editRuleAria": "ルール {name} を編集",
  "consumers.osc.copyRuleAria": "ルール {name} をコピー",
  "consumers.osc.ruleCopyName": "{name} のコピー",
  "consumers.osc.ruleCopied": "ルールをコピーしました。保存すると反映されます",
  "consumers.osc.deleteRuleAria": "ルール {name} を削除",
  "consumers.osc.dialogTitleNew": "連携ルールを追加",
  "consumers.osc.dialogTitleEdit": "連携ルールを編集",
  "consumers.osc.dialogDescription":
    "メッセージが一致すると、VRChat のアバターパラメーターに指定した値を送信します。",
  "consumers.osc.addRule": "ルールを追加",
  "consumers.osc.param": "パラメーター名",
  "consumers.osc.paramHint": "完全なアドレスは自動で補完されます。",
  "consumers.osc.paramPlaceholder": "例：GiftTrigger",
  "consumers.osc.paramSearchEmpty":
    "一致するパラメーターはありません。入力した名前のまま保存できます。",
  "consumers.osc.paramSearchHint": "入力して検索を開始",
  "consumers.osc.paramSearchLimit": "最初の {limit} 件のみ表示しています。",
  "consumers.osc.paramSearchResults": "パラメーターの検索結果",
  "consumers.osc.valueType": "パラメーターの種類",
  "consumers.osc.valueTypeBool": "オン・オフ（bool）",
  "consumers.osc.valueTypeInt": "整数（int）",
  "consumers.osc.valueTypeFloat": "小数（float）",
  "consumers.osc.valueTypeShortBool": "オン・オフ",
  "consumers.osc.valueTypeShortInt": "整数",
  "consumers.osc.valueTypeShortFloat": "小数",
  "consumers.osc.value": "トリガー値",
  "consumers.osc.valueHintInt": "32 ビット整数",
  "consumers.osc.valueHintFloat": "例：1.0",
  "consumers.osc.empty":
    "ルールはまだありません。追加すると、一致したメッセージで VRChat のアバターパラメーターを操作できます。",
  "consumers.osc.testNeedsSave": "先に保存してからテストを送信してください",
  "consumers.osc.testFailed": "テストに失敗しました",
  "consumers.osc.invalidValue": "トリガー値の形式が種類と一致しません",
  "consumers.osc.totalRules": "{count} 件のルール",
  "consumers.osc.lastError": "最新のエラー：{message}",
  "consumers.osc.testSent": "テストを送信しました",
  "consumers.osc.ruleAdded": "ルールを追加しました。保存すると反映されます",
  "consumers.osc.ruleUpdated": "ルールを更新しました。保存すると反映されます",
  "consumers.osc.ruleDeleted": "ルールを削除しました。保存すると反映されます",
  "consumers.osc.ruleDeleteTitle": "このルールを削除しますか？",
  "consumers.osc.ruleDeleteDescription":
    "削除すると、このルールはアバターパラメーターを操作しなくなります。",

  "consumers.vts.action": "実行するアクション",
  "consumers.vts.actionHotkey": "ホットキーを実行",
  "consumers.vts.actionParameter": "パラメーターを注入",
  "consumers.vts.addParameter": "パラメーターを追加",
  "consumers.vts.addRule": "ルールを追加",
  "consumers.vts.connectFailed": "接続に失敗しました：{message}",
  "consumers.vts.connection.connected": "接続済み",
  "consumers.vts.connection.connecting": "接続中",
  "consumers.vts.connection.disabled": "無効",
  "consumers.vts.connection.retrying": "再接続待ち",
  "consumers.vts.connection.unverified": "未認証",
  "consumers.vts.connectionHint":
    "先に VTube Studio の設定でプラグイン API を許可してください。初回接続では VTube Studio 内で承認が必要なダイアログが表示されます。",
  "consumers.vts.connectionTitle": "VTube Studio インスタンス",
  "consumers.vts.copyRuleAria": "ルール {name} をコピー",
  "consumers.vts.customParametersEmpty":
    "カスタムパラメーターはまだありません。追加して保存すると、接続時に作成が試みられます。",
  "consumers.vts.customParametersHint":
    "手動で追加して保存すると、VTube Studio に作成リクエストが送られます。1 プラグインあたり最大 100 個です。",
  "consumers.vts.customParametersSaveHint":
    "名前は 4–32 文字の英数字です。項目を削除しても、VTube Studio 側で作成済みのパラメーターは削除されません。",
  "consumers.vts.customParametersTitle": "カスタムパラメーター",
  "consumers.vts.defaultRuleName": "連携トリガー",
  "consumers.vts.deleteParameterAria": "パラメーター {name} を削除",
  "consumers.vts.deleteRuleAria": "ルール {name} を削除",
  "consumers.vts.description":
    "1 つの VTube Studio インスタンスに接続し、一致したライブメッセージで現在のモデルのホットキーを実行したり、入力パラメーターに値を注入したりします。",
  "consumers.vts.dialogDescription":
    "メッセージが一致したら、VTube Studio のホットキーを実行するか、入力パラメーターに値を注入します。",
  "consumers.vts.dialogTitleEdit": "VTS ルールを編集",
  "consumers.vts.dialogTitleNew": "VTS ルールを追加",
  "consumers.vts.droppedStatus": "キュー満杯で破棄 {count} 回",
  "consumers.vts.editParameterAria": "パラメーター {name} を編集",
  "consumers.vts.editRuleAria": "ルール {name} を編集",
  "consumers.vts.emptyRules":
    "ルールはまだありません。追加すると、一致したメッセージでホットキーを実行したりパラメーターを注入できます。",
  "consumers.vts.enabled": "VTube Studio 連携を有効にする",
  "consumers.vts.forget": "認証を忘れる",
  "consumers.vts.forgetFailed": "認証の削除に失敗しました：{message}",
  "consumers.vts.forgetHint":
    "現在のインスタンスから切断し、認証を削除します。別のインスタンスに接続する前に必要です。",
  "consumers.vts.forgotten": "現在の認証を削除して切断しました",
  "consumers.vts.host": "インスタンスのアドレス",
  "consumers.vts.hotkey": "ホットキー",
  "consumers.vts.hotkeyEmpty":
    "利用可能なホットキーがありません。VTube Studio に接続してモデルを読み込んでください。",
  "consumers.vts.hotkeyHint":
    "接続中の VTube Studio モデルのホットキーです。モデルを切り替えると一覧が自動更新されます。",
  "consumers.vts.hotkeyInvalid":
    "ホットキー ID が無効か長すぎます。選択し直してください。",
  "consumers.vts.hotkeyPlaceholder": "利用可能なホットキーを選択",
  "consumers.vts.hotkeyRequired": "実行するホットキーを選択してください。",
  "consumers.vts.hotkeyResetHint":
    "0 の場合は復帰しません。それ以外は指定時間後に同じホットキーをもう一度トリガーします。",
  "consumers.vts.hotkeyResetShort": "{ms} ミリ秒後にもう一度トリガー",
  "consumers.vts.hotkeyStale": "現在利用不可：{id}",
  "consumers.vts.lastError": "直近のエラー",
  "consumers.vts.missedStatus": "未接続でスキップ {count} 回",
  "consumers.vts.noMatchingOptions": "一致する項目がありません",
  "consumers.vts.parameter": "入力パラメーター",
  "consumers.vts.parameterAdded":
    "パラメーターを追加しました。保存後に作成されます",
  "consumers.vts.parameterCount": "{count} / {limit}",
  "consumers.vts.parameterDefault": "既定値",
  "consumers.vts.parameterDefaultRange":
    "既定値は最小値と最大値の間にしてください。",
  "consumers.vts.parameterDefaultShort": "既定値 {value}",
  "consumers.vts.parameterDialogDescription":
    "設定を保存して接続すると、このパラメーターは VTube Studio で作成または更新されます。",
  "consumers.vts.parameterDialogEdit": "カスタムパラメーターを編集",
  "consumers.vts.parameterDialogNew": "カスタムパラメーターを追加",
  "consumers.vts.parameterEmpty":
    "利用可能なパラメーターがありません。先に VTube Studio に接続してください。",
  "consumers.vts.parameterExplanation": "説明（任意）",
  "consumers.vts.parameterExplanationHint": "最大 {limit} 文字です。",
  "consumers.vts.parameterExplanationPlaceholder":
    "例：ギフトを受け取ったときのリアクション",
  "consumers.vts.parameterExplanationTooLong":
    "説明は {limit} 文字以内にしてください。",
  "consumers.vts.parameterHint":
    "自動復帰を設定しない場合、値は 1 回だけ注入されます。VTube Studio は次の更新が約 1 秒ないと、他の入力元の値に戻します。自動復帰を設定すると、指定時間後に復帰値をもう一度注入します。",
  "consumers.vts.parameterInvalid":
    "パラメーター名が無効です。選択し直してください。",
  "consumers.vts.parameterMax": "最大値",
  "consumers.vts.parameterMin": "最小値",
  "consumers.vts.parameterName": "パラメーター名",
  "consumers.vts.parameterNameDuplicate":
    "同じ名前のカスタムパラメーターが既にあります。",
  "consumers.vts.parameterNameHint":
    "4–32 文字の半角英数字。空白や記号は使えません。",
  "consumers.vts.parameterNameInvalid":
    "パラメーター名は 4–32 文字の半角英数字で入力してください。",
  "consumers.vts.parameterNamePlaceholder": "例：GiftReaction",
  "consumers.vts.parameterNameRequired": "パラメーター名を入力してください。",
  "consumers.vts.parameterPlaceholder": "利用可能なパラメーターを選択",
  "consumers.vts.parameterRangeInvalid": "最小値は最大値を超えられません。",
  "consumers.vts.parameterRemoved":
    "パラメーターを一覧から削除しました。保存後に反映されます",
  "consumers.vts.parameterRequired": "注入するパラメーターを選択してください。",
  "consumers.vts.parameterStale": "現在利用不可：{name}",
  "consumers.vts.parameterUpdated":
    "パラメーターを更新しました。保存後に反映されます",
  "consumers.vts.parameterValueLimit":
    "値は -{limit} から {limit} の間で入力してください。",
  "consumers.vts.parameterValuesFinite": "有効な数値を入力してください。",
  "consumers.vts.parameterValuesHint":
    "値の範囲は -{limit} から {limit}。既定値は最小値と最大値の間にしてください。",
  "consumers.vts.parametersLimitReached":
    "カスタムパラメーターは最大 {limit} 個です（VTube Studio の 1 プラグインあたりの上限）。",
  "consumers.vts.resetValueInvalid":
    "復帰値は -{limit} から {limit} の数値にしてください。",
  "consumers.vts.port": "API ポート",
  "consumers.vts.reconnecting": "VTube Studio に再接続しています",
  "consumers.vts.verified": "認証に成功しました。VTube Studio に接続しています",
  "consumers.vts.reconnect": "再接続",
  "consumers.vts.refreshAssets": "ホットキーとパラメーターを更新",
  "consumers.vts.refreshFailed": "更新に失敗しました：{message}",
  "consumers.vts.refreshNeedsConnection":
    "先に VTube Studio に接続してください。",
  "consumers.vts.refreshed": "ホットキーとパラメーターを更新しました",
  "consumers.vts.ruleAdded": "ルールを追加しました。保存後に反映されます",
  "consumers.vts.ruleCopied": "ルールを複製しました。保存後に反映されます",
  "consumers.vts.ruleCopyName": "{name} のコピー",
  "consumers.vts.ruleDeleteDescription":
    "削除すると、このルールはホットキーを実行したりパラメーターを注入したりしなくなります。",
  "consumers.vts.ruleDeleteTitle": "この VTS ルールを削除しますか？",
  "consumers.vts.ruleDeleted": "ルールを削除しました。保存後に反映されます",
  "consumers.vts.ruleDisabled": "無効",
  "consumers.vts.ruleNamePlaceholder": "例：ギフトで照れ表情を出す",
  "consumers.vts.ruleTest": "テストを送信",
  "consumers.vts.ruleUpdated": "ルールを更新しました。保存後に反映されます",
  "consumers.vts.rulesDescription":
    "プラットフォーム・種類・スタイル・金額でメッセージを照合し、上から最初に一致したルールだけがホットキーを実行するかパラメーターを注入します。",
  "consumers.vts.rulesTitle": "トリガールール",
  "consumers.vts.saveFirst":
    "認証または接続の前に、現在の変更を保存してください。",
  "consumers.vts.searchHotkeys": "ホットキー名・種類・ID を検索",
  "consumers.vts.searchParameters": "パラメーター名または作成者を検索",
  "consumers.vts.sentStatus": "実行 {count} 回",
  "consumers.vts.queuedStatus": "待機 {count} 件",
  "consumers.vts.failedStatus": "送信失敗 {count} 回",
  "consumers.vts.testFailedDetail": "テストに失敗しました：{message}",
  "consumers.vts.testNeedsSave": "保存してからテストを送信してください",
  "consumers.vts.testSent": "テストを送信しました",
  "consumers.vts.title": "VTube Studio 連携",
  "consumers.vts.totalRules": "{count} 件のルール",
  "consumers.vts.unnamedRule": "名前のないルール",
  "consumers.vts.value": "注入する値",
  "consumers.vts.valueHint": "範囲は -{limit} から {limit} です。",
  "consumers.vts.valueInvalid":
    "注入する値は -{limit} から {limit} の数値にしてください。",
  "consumers.vts.verifiedHint":
    "現在の認証はこのアドレスとポートのインスタンス専用です。別のインスタンスに接続するには、先に認証を削除して再認証してください。",
  "consumers.vts.verifyAndConnect": "認証して接続",
  "consumers.vts.verifyHint":
    "既定は 127.0.0.1、ポート 8001 です。接続する前に有効スイッチとアドレスを保存してください。",
  "consumers.dglab.title": "コヨーテ操作",
  "consumers.dglab.description":
    "DG-LAB 4 アプリとペアリングすると、一致したライブメッセージでチャンネル強度を一時的に上げ、選択した波形を再生します。",
  "consumers.dglab.enabled": "コヨーテ操作を有効にする",
  "consumers.dglab.pairedStatus": "接続中のアプリ {count} 件",
  "consumers.dglab.sentStatus": "実行 {count} 回",
  "consumers.dglab.missedStatus": "スキップ {count} 回",
  "consumers.dglab.lastError": "最新のエラー：{message}",
  "consumers.dglab.pairingTitle": "スマートフォンをペアリング",
  "consumers.dglab.pairingDescription":
    "DG-LAB 4 アプリのホームで「Socket コントロール」を選び、下のコードをスキャンします。",
  "consumers.dglab.pairingQR": "ペアリング用 QR コード",
  "consumers.dglab.copyLink": "ペアリングリンクをコピー",
  "consumers.dglab.linkCopied": "コピーしました",
  "consumers.dglab.linkCopySuccess": "ペアリングリンクをコピーしました",
  "consumers.dglab.linkCopyFailed":
    "コピーできませんでした。アドレスを選択して手動でコピーしてください。",
  "consumers.dglab.refresh": "アドレスを更新",
  "consumers.dglab.refreshDevices": "デバイスを更新",
  "consumers.dglab.refreshFailed": "更新に失敗しました：{message}",
  "consumers.dglab.pairingHint":
    "スマートフォンとこのコンピューターは同じネットワークに接続する必要があります。",
  "consumers.dglab.pairingLoopbackTitle":
    "スマートフォンからまだ接続できません",
  "consumers.dglab.pairingLoopbackHint":
    "現在ウェブサーバーはこのコンピューターからのみ接続できます。設定で待ち受けアドレスを 0.0.0.0 に変更して再起動し、LAN のアドレスでコンソールを開いてください。",
  "consumers.dglab.pairingHTTPSHint":
    "HTTPS が有効です。スマートフォンが現在の証明書を信頼できない場合、ペアリングに失敗します。ペアリング中だけ HTTPS を無効にすることもできます。",
  "consumers.dglab.pairingCustom": "カスタム",
  "consumers.dglab.pairingCustomScheme": "プロトコル",
  "consumers.dglab.pairingCustomHost": "IP またはドメイン",
  "consumers.dglab.pairingCustomPort": "ポート",
  "consumers.dglab.pairingCustomHostPlaceholder":
    "例：192.168.1.10 または example.com",
  "consumers.dglab.pairingCustomHint":
    "カスタムアドレスはこのページのペアリングリンクと QR コードにだけ使われ、保存されません。ページを再読み込みすると元に戻ります。ポートを空にすると、プロトコルの既定ポートを使います。",
  "consumers.dglab.pairingCustomInvalid":
    "有効な IP またはドメインを入力してください。ポートは空欄、または 1〜65535 で入力してください。",
  "consumers.dglab.pairingWaiting": "スマートフォンの接続を待っています…",
  "consumers.dglab.pairingMissing":
    "利用できるペアリングアドレスがありません。待ち受けアドレスとポートを確認してください。",
  "consumers.dglab.deviceTitle": "操作するデバイス",
  "consumers.dglab.deviceAutomatic": "自動選択",
  "consumers.dglab.deviceHint":
    "「自動選択」は接続中の最初の郊狼を使用します。複数選択すると、すべてのデバイスを同時に作動させます。",
  "consumers.dglab.deviceBattery": "バッテリー {battery}%",
  "consumers.dglab.deviceIntensity": "A {a} / B {b}",
  "consumers.dglab.deviceConnected": "接続中",
  "consumers.dglab.deviceDisconnected": "未接続",
  "consumers.dglab.deviceUnsupported": "（非対応）",
  "consumers.dglab.deviceUnsupportedHint":
    "他の DG-LAB デバイスは接続するとここに表示されますが、このバージョンでは郊狼のみ制御できるため、ルールでは使用できません。",
  "consumers.dglab.maxIntensity": "強度の上限",
  "consumers.dglab.maxIntensityHint":
    "最終的な出力強度（アプリの基本強度＋一時強度）はこの値（1–200）を超えません。基本強度がすでに上限を超えている場合は一時強度を追加せず、アプリ側の快適上限がさらに低い場合もあります。",
  "consumers.dglab.customWaveformTitle": "利用可能な波形",
  "consumers.dglab.builtinWaveformTitle": "内蔵波形",
  "consumers.dglab.builtinWaveformHint":
    "内蔵波形は {count} 個です。選択するとプレビューでき、ルールは変更されません。",
  "consumers.dglab.builtinWaveformDialogTitle": "内蔵波形プレビュー",
  "consumers.dglab.previewWaveformSelect": "内蔵波形を選択",
  "consumers.dglab.customWaveformHint":
    "APP が出力した .pulse ファイルをアップロードします。内容は設定と一緒に保存されます。1 ファイル 128 KB まで、最大 10 セクション、1 セクションあたり 2〜10000 個の形状点です。4 種類の周波数モード、1x/2x/4x 速度、休憩区間に対応します。トリガーは最長 60 秒で、それ以降は再生されません。",
  "consumers.dglab.customWaveformHardwareHint":
    "解析結果は強度エンベロープの生成にのみ使われます。実際の強度・周波数・体感はハードウェアとアプリの動作によって異なります。",
  "consumers.dglab.customWaveformEmpty": "未設定",
  "consumers.dglab.customWaveformSet":
    "設定済み · {sections} 小節 · {seconds} 秒",
  "consumers.dglab.customWaveformBroken":
    "内容が無効です。もう一度アップロードしてください。",
  "consumers.dglab.customWaveformUpload": "アップロード",
  "consumers.dglab.customWaveformReplace": "置き換え",
  "consumers.dglab.customWaveformClear": "削除",
  "consumers.dglab.customWaveformCleared":
    "カスタム{index}を削除しました。保存すると反映されます",
  "consumers.dglab.customWaveformClearRules":
    "カスタム{index}を削除し、{count} 件のルールを波形なしに変更しました。保存すると反映されます",
  "consumers.dglab.customWaveformSaved":
    "カスタム{index}を読み込みました：{sections} 小節、{seconds} 秒。保存すると設定に書き込まれます",
  "consumers.dglab.customWaveformInvalid":
    ".pulse ファイルを解析できません：{message}",
  "consumers.dglab.customWaveformTooLarge":
    "ファイルが {limit} KB を超えています",
  "consumers.dglab.customWaveformReadFailed":
    "ファイルを読み込めませんでした。もう一度お試しください。",
  "consumers.dglab.customWaveformMissing":
    "このルールが参照するカスタム波形は削除されています。選び直してください。",
  "consumers.dglab.customWaveformPreview": "プレビュー",
  "consumers.dglab.previewTitle": "波形プレビュー",
  "consumers.dglab.previewDescription":
    "プレビューは参考用です。実際の強度・周波数・体感はハードウェアとアプリの動作によって異なります。",
  "consumers.dglab.previewLoading": "波形を解析しています…",
  "consumers.dglab.previewEmpty": "このスロットにはまだ波形がありません。",
  "consumers.dglab.previewFailed": "波形を解析できませんでした：{message}",
  "consumers.dglab.previewPlay": "再生",
  "consumers.dglab.previewPause": "一時停止",
  "consumers.dglab.previewSeek": "再生位置",
  "consumers.dglab.previewAmplitude": "振幅",
  "consumers.dglab.previewFrequency": "周波数",
  "consumers.dglab.previewSection": "セクション",
  "consumers.dglab.previewRest": "休憩",
  "consumers.dglab.previewFrame": "フレーム",
  "consumers.dglab.previewSections": "セクション",
  "consumers.dglab.previewSpeed": "速度",
  "consumers.dglab.previewDuration": "プレビュー時間",
  "consumers.dglab.previewRestTime": "休憩",
  "consumers.dglab.previewFrames": "プレビューフレーム数",
  "consumers.dglab.previewTruncated":
    "波形が 60 秒を超えています。プレビューとトリガーは先頭 60 秒のみを使用します。",
  "consumers.dglab.rulesTitle": "トリガールール",
  "consumers.dglab.rulesDescription":
    "プラットフォーム、種類、スタイル、金額で絞り込みます。ルールごとにデバイス、チャンネル、波形、強度を指定でき、一致するとチャンネル強度を一時的に上げて波形を再生します。",
  "consumers.dglab.connectedDevices": "接続中のデバイス",
  "consumers.dglab.appNumber": "アプリ {index}",
  "consumers.dglab.noDevices": "接続中のデバイスはありません",
  "consumers.dglab.addRule": "ルールを追加",
  "consumers.dglab.totalRules": "{count} 件のルール",
  "consumers.dglab.empty":
    "ルールはまだありません。追加すると、一致したメッセージでコヨーテが動作します。",
  "consumers.dglab.defaultRuleName": "ギフトで作動",
  "consumers.dglab.unnamedRule": "名前のないルール",
  "consumers.dglab.ruleDisabled": "停止中",
  "consumers.dglab.ruleTest": "テスト送信",
  "consumers.dglab.testNeedsSave": "先に保存してからテストしてください",
  "consumers.dglab.testSent": "テストを送信しました",
  "consumers.dglab.testFailedDetail": "テストに失敗しました：{message}",
  "consumers.dglab.ruleAdded": "ルールを追加しました。保存後に有効になります。",
  "consumers.dglab.ruleUpdated":
    "ルールを更新しました。保存後に有効になります。",
  "consumers.dglab.ruleDeleted": "ルールを削除しました。保存後に反映されます。",
  "consumers.dglab.ruleCopied":
    "ルールをコピーしました。保存後に有効になります。",
  "consumers.dglab.ruleCopyName": "{name} のコピー",
  "consumers.dglab.copyRuleAria": "ルール {name} をコピー",
  "consumers.dglab.editRuleAria": "ルール {name} を編集",
  "consumers.dglab.deleteRuleAria": "ルール {name} を削除",
  "consumers.dglab.ruleDeleteTitle": "この操作ルールを削除しますか？",
  "consumers.dglab.ruleDeleteDescription":
    "削除すると、このルールはコヨーテを作動させなくなります。",
  "consumers.dglab.dialogTitleNew": "操作ルールを追加",
  "consumers.dglab.dialogTitleEdit": "操作ルールを編集",
  "consumers.dglab.dialogDescription":
    "一致するとチャンネル強度を一時的に上げ、選択した波形を再生します。時間が経つと元に戻ります。",
  "consumers.dglab.ruleNamePlaceholder": "例：高額ギフトで作動",
  "consumers.dglab.saveHint": "保存すると反映されます。",
  "consumers.dglab.channel": "チャンネル",
  "consumers.dglab.channelA": "A チャンネル",
  "consumers.dglab.channelB": "B チャンネル",
  "consumers.dglab.intensity": "一時強度",
  "consumers.dglab.intensityHint": "0 の場合、強度は上げません（0–200）。",
  "consumers.dglab.duration": "継続時間（ミリ秒）",
  "consumers.dglab.durationHint":
    "100–60000 ミリ秒。終了すると一時強度は 0 に戻ります。",
  "consumers.dglab.waveform": "波形",
  "consumers.dglab.waveformNone": "波形なし",
  "consumers.dglab.waveformSteady": "木陰",
  "consumers.dglab.waveformBreathe": "呼吸",
  "consumers.dglab.waveformTide": "潮汐",
  "consumers.dglab.waveformPulse": "パルス",
  "consumers.dglab.waveformTap": "変速タップ",
  "consumers.dglab.waveformHeartbeat": "心拍",
  "consumers.dglab.waveformBubble": "バブル",
  "consumers.dglab.waveformRhythm": "リズム",
  "consumers.dglab.waveformWave": "電波",
  "consumers.dglab.waveformClimb": "クライミング",
  "consumers.dglab.waveformCustom1": "カスタム1",
  "consumers.dglab.waveformCustom2": "カスタム2",
  "consumers.dglab.waveformCustom3": "カスタム3",
  "consumers.dglab.waveformHint":
    "組み込み波形、または「カスタム波形」で設定済みのスロットを使えます。",
  "consumers.dglab.pulseErrEmpty": "ファイルの内容が空です。",
  "consumers.dglab.pulseErrSize": "ファイルが {limit} KB を超えています。",
  "consumers.dglab.pulseErrPrefix":
    "Dungeonlab+pulse: プレフィックスがなく、APP が書き出した .pulse ファイルではありません。",
  "consumers.dglab.pulseErrMeta":
    "ファイル先頭のパラメータ形式が正しくありません。",
  "consumers.dglab.pulseErrSpeed": "再生速度は 1x、2x、4x のみ対応しています。",
  "consumers.dglab.pulseErrRest": "休憩時間が上限の {limit} 秒を超えています。",
  "consumers.dglab.pulseErrSections": "小節数が上限の {limit} を超えています。",
  "consumers.dglab.pulseErrNoSection": "有効な小節がありません。",
  "consumers.dglab.pulseErrSection":
    "第 {section} 小節のデータを解析できません。",
  "consumers.dglab.pulseErrPoints":
    "第 {section} 小節の形状点は {min}〜{max} 個にしてください。",
  "consumers.dglab.pulseErrDuration":
    "波形の長さが {seconds} 秒で、上限の {limit} 秒を超えています。",
  "consumers.dglab.summaryChannel": "{channel} チャンネル",
  "consumers.dglab.summaryIntensity": "強度 +{intensity}",
  "consumers.dglab.summaryDuration": "{seconds} 秒",
  "consumers.dglab.actionRequired":
    "波形を選ぶか、一時強度を入力してください。",
  "consumers.dglab.intensityInvalid":
    "一時強度は 0–200 の範囲で入力してください。",
  "consumers.dglab.durationInvalid":
    "継続時間は 100–60000 ミリ秒の範囲で入力してください。",

  "consumers.webhook.title": "Webhook 送信",
  "consumers.webhook.description":
    "メッセージが一致すると、完全な JSON データを自分のサービスに送信します。",
  "consumers.webhook.enabled": "Webhook 送信を有効にする",
  "consumers.webhook.timeout": "リクエストのタイムアウト（ミリ秒）",
  "consumers.webhook.deliveredStatus": "{count} 回送信済み",
  "consumers.webhook.failedStatus": "{count} 回失敗",
  "consumers.webhook.queuedStatus": "送信待ち {count} 件",
  "consumers.webhook.droppedStatus": "{count} 件スキップ済み",
  "consumers.webhook.lastError": "最新のエラー：{message}",
  "consumers.webhook.rulesTitle": "トリガールール",
  "consumers.webhook.rulesDescription":
    "プラットフォーム、種類、スタイル、金額で絞り込み、一致したメッセージをルールのアドレスに送信します。",
  "consumers.webhook.addRule": "ルールを追加",
  "consumers.webhook.totalRules": "{count} 件のルール",
  "consumers.webhook.empty":
    "ルールはまだありません。追加すると、一致したメッセージが入力したアドレスに送信されます。",
  "consumers.webhook.defaultRuleName": "ギフト送信",
  "consumers.webhook.unnamedRule": "名前のないルール",
  "consumers.webhook.url": "送信先アドレス",
  "consumers.webhook.urlPlaceholder": "https://example.com/live-rechat",
  "consumers.webhook.urlHint":
    "POST を受け取れる http:// または https:// のアドレスです。",
  "consumers.webhook.urlRequired": "送信先アドレスを入力してください",
  "consumers.webhook.urlInvalid":
    "アドレスは http:// または https:// で始まる必要があります。",
  "consumers.webhook.payloadNote":
    "JSON にはルール ID、送信時刻、完全なメッセージが含まれます。",
  "consumers.webhook.dialogTitleNew": "送信ルールを追加",
  "consumers.webhook.dialogTitleEdit": "送信ルールを編集",
  "consumers.webhook.dialogDescription":
    "一致すると、完全なメッセージを JSON で指定したアドレスに送信します。",
  "consumers.webhook.ruleNamePlaceholder":
    "例：高額ギフトを自分のサービスに送信",
  "consumers.webhook.ruleTest": "テストを送信",
  "consumers.webhook.testSent": "テストを送信しました",
  "consumers.webhook.testFailedDetail": "テストに失敗しました：{message}",
  "consumers.webhook.testNeedsSave": "先に保存してからテストを送信してください",
  "consumers.webhook.ruleAdded": "ルールを追加しました。保存すると反映されます",
  "consumers.webhook.ruleUpdated":
    "ルールを更新しました。保存すると反映されます",
  "consumers.webhook.ruleDeleted":
    "ルールを削除しました。保存すると反映されます",
  "consumers.webhook.ruleCopied":
    "ルールをコピーしました。保存すると反映されます",
  "consumers.webhook.ruleCopyName": "{name} のコピー",
  "consumers.webhook.copyRuleAria": "ルール {name} をコピー",
  "consumers.webhook.editRuleAria": "ルール {name} を編集",
  "consumers.webhook.deleteRuleAria": "ルール {name} を削除",
  "consumers.webhook.ruleDisabled": "無効",
  "consumers.webhook.ruleDeleteTitle": "この送信ルールを削除しますか？",
  "consumers.webhook.ruleDeleteDescription":
    "削除すると、このアドレスへの送信は行われなくなります。",
  "consumers.webhook.saveHint": "保存すると反映されます。",

  "settings.title": "設定",
  "settings.description":
    "実行、接続、ブラウザーの自動化、診断情報を管理します。「再起動後に反映」と表示された項目は、再起動後にのみ適用されます。",
  "settings.generalTitle": "実行設定",
  "settings.gifts": "ギフト一覧",
  "settings.giftsHint":
    "起動時に必要に応じて更新され、24 時間を超えると再取得されます。",
  "settings.refreshGifts": "ギフト一覧を更新",
  "settings.giftsRefreshing": "ギフトを更新中…",
  "settings.giftsRefreshed": "ギフト一覧を更新しました",
  "settings.giftsRefreshPartial":
    "一部のプラットフォームのギフト一覧を更新できませんでした：{message}",
  "settings.giftsRefreshFailed": "ギフト一覧の更新に失敗しました：{message}",
  "settings.themeTitle": "アプリのテーマ",
  "settings.themeHint": "自動：ブラウザーの明暗設定に合わせます。",
  "settings.languageTitle": "表示言語",
  "settings.languageHint":
    "切り替えると画面はすぐに更新されます。保存すると設定ファイルに書き込まれ、ターミナルの起動メッセージは次回の起動時に反映されます。",
  "settings.logTitle": "ログ",
  "settings.logLevel": "ログレベル",
  "settings.logLevelHint":
    "「デバッグ」はより詳細を記録し、「情報」は実行状態と Web ページへのアクセスを記録します。",
  "settings.logLevelDebug": "デバッグ",
  "settings.logLevelInfo": "情報",
  "settings.logLevelWarn": "警告",
  "settings.logLevelError": "エラー",
  "settings.logOutput": "ログ出力",
  "settings.logOutputFile": "コンソールとファイル",
  "settings.logOutputStdout": "コンソールのみ",
  "settings.logOutputHint":
    "「コンソールとファイル」はログフォルダーに書き込みます。「コンソールのみ」ではファイルを作成しません。",
  "settings.logDir": "ログフォルダー",
  "settings.logDirPlaceholder": "既定：プログラムのフォルダー/logs",
  "settings.logDirHint": "相対パスはプログラムのフォルダーを基準にします。",
  "settings.logMax": "ログの最大サイズ（MB）",
  "settings.logMaxHint": "超えると古いログから削除します。",
  "settings.connectionTitle": "接続設定",
  "settings.connectionHint":
    "コンソールへのアクセス、HTTPS、リバースプロキシを設定します。",
  "settings.host": "Web の待ち受けアドレス",
  "settings.hostHint":
    "127.0.0.1 はこのコンピューターのみ、0.0.0.0 は他のデバイスからのアクセスを許可します。",
  "settings.firewallFix": "接続設定を修復",
  "settings.firewallFixing": "管理者の許可を待機中…",
  "settings.firewallFixed":
    "TCP ポート {port} を一時的に許可しました。プログラムの終了またはシステムの再起動で無効になります",
  "settings.firewallCancelled":
    "管理者権限を取得できませんでした。再試行して許可してください。",
  "settings.firewallLocalOnly":
    "このプログラムを実行しているコンピューターで操作してください。",
  "settings.firewallLoopback":
    "先に Web の待ち受けアドレスを 0.0.0.0 または LAN のアドレスに変更し、保存して再起動してから再試行してください。",
  "settings.firewallUnsupported":
    "このシステムは一時的なファイアウォールルールに対応していません。システムのファイアウォールで手動で許可してください。",
  "settings.firewallFixFailed":
    "ファイアウォールの設定が完了しませんでした：{message}",
  "settings.port": "Web ポート",
  "settings.httpsTitle": "HTTPS",
  "settings.httpsEnabled": "HTTPS を有効にする",
  "settings.httpsHint":
    "オンにすると、コンソールとコメントオーバーレイは https のアドレスに切り替わります。",
  "settings.httpsMissing":
    "先に証明書と秘密鍵を読み込んでから、HTTPS を有効にしてください。",
  "settings.certTitle": "証明書と秘密鍵",
  "settings.certLabel": "証明書（公開鍵）",
  "settings.keyLabel": "秘密鍵",
  "settings.certChoose": "ファイルを選択",
  "settings.certImported": "読み込み済み（内容は非表示）",
  "settings.certNotImported": "未読み込み",
  "settings.certClear": "証明書を削除",
  "settings.certHint":
    "PEM 形式で暗号化されていない証明書と秘密鍵を選択します。このコンピューターにのみ保存されます。",
  "settings.certFileHint":
    "証明書ファイルがある場合は、起動引数や環境変数で指定することもできます。",
  "settings.certExternalHint":
    "証明書と秘密鍵は起動引数または環境変数で指定されているため、ページからの読み込みは無効です。",
  "settings.certReadFailed": "ファイルを読み込めませんでした：{message}",
  "settings.certTooLarge":
    "ファイルは 512 KB 以下にしてください。選択し直してください。",
  "settings.certInvalid":
    "証明書が有効な PEM ファイルではありません。選択し直してください。",
  "settings.keyInvalid":
    "秘密鍵が有効な PEM ファイルではありません。選択し直してください。",
  "settings.certImportedHint":
    "読み込みました。保存して再起動すると反映されます。",
  "settings.certCleared": "削除しました。保存して再起動すると反映されます。",
  "settings.proxyTitle": "信頼するリバースプロキシ",
  "settings.trustedProxies": "プロキシのアドレスまたは IP 範囲",
  "settings.trustedProxiesPlaceholder": "127.0.0.1, 10.0.0.0/8",
  "settings.trustedProxiesHint":
    "これらのプロキシ経由のアクセスログには実際の訪問者のアドレスが記録されます。複数指定する場合は半角コンマで区切ります。",
  "settings.trustedProxiesNote":
    "訪問者のアドレスはログにのみ使われ、アクセス権限には影響しません。",
  "settings.browserAutomationTitle": "ブラウザーの自動化",
  "settings.browserExecutable": "ブラウザーのプログラム",
  "settings.browserExecutableHint":
    "空欄の場合は既定のブラウザー、Chrome、Edge を試します。Firefox とその派生ブラウザーはログイン情報を自動で読み取れません。",
  "settings.browserAutomationDescription":
    "ログインでは専用のウィンドウが開き、完了すると自動で保存されます。普段使うブラウザーには影響しません。",
  "settings.loginTimeout": "ログインの待ち時間（秒）",
  "settings.loginTimeoutHint": "タイムアウト後は再試行できます。",
  "settings.diagnosticsTitle": "システム診断",
  "settings.diagnosticsDescription":
    "接続や動作に問題があるときは、この情報をコピーして一緒に報告してください。",
  "settings.diagnostics.version": "プログラムのバージョン",
  "settings.diagnostics.commit": "コミット",
  "settings.diagnostics.buildTime": "ビルド日時",
  "settings.diagnostics.go": "golang ビルド",
  "settings.diagnostics.system": "システム",
  "settings.diagnostics.uptime": "稼働時間",
  "settings.diagnostics.host": "待ち受けアドレス",
  "settings.diagnostics.sources": "接続中のプラットフォーム",
  "settings.diagnostics.engine": "処理済みメッセージ",
  "settings.diagnostics.dropped": "破棄したメッセージ",
  "settings.diagnostics.present": "在席の保持",
  "settings.diagnostics.webClients": "コメントオーバーレイのクライアント",
  "settings.diagnostics.oscSent": "OSC 送信",
  "settings.diagnostics.webhookSent": "Webhook 送信",
  "settings.diagnostics.mappings": "メッセージスタイル",
  "settings.diagnostics.dbSize": "データベースのサイズ",
  "settings.diagnostics.goroutines": "goroutine 数",
  "settings.diagnostics.memory": "メモリ使用量",
  "settings.diagnostics.memoryValue": "{value} MB",
  "settings.diagnostics.avatarCache": "キャッシュ済みアバター",
  "settings.diagnostics.failed": "診断情報を読み込めませんでした",
  "settings.restartBadge": "再起動後に反映",
  "settings.browserExecutablePlaceholder":
    "ブラウザーのプログラムの完全なパスを入力",
  "settings.generalHint": "プログラムの動作を変更します。",
  "settings.diagnostics.bytesMB": "{value} MB",
  "settings.diagnostics.bytesKB": "{value} KB",
  "settings.diagnostics.refreshHint":
    "接続に問題があるときは、まず更新してから診断情報をメンテナーに送ってください。",
  "settings.diagnostics.refresh": "診断を更新",
  "settings.diagnostics.pathsTitle": "ファイルの場所",
  "settings.diagnostics.pathsHint":
    "既定ではプログラムのフォルダーに従います。",
  "settings.diagnostics.pathsFile": "ファイル",
  "settings.diagnostics.pathsLocation": "場所",
  "settings.diagnostics.pathsConfig": "設定ファイル",
  "settings.diagnostics.pathsData": "データフォルダー",
  "settings.diagnostics.pathsDatabase": "データベース",
  "settings.diagnostics.pathsExecutable": "プログラムの場所",
  "settings.diagnostics.pathsOverrideHint":
    "次の項目は環境変数またはコマンドラインで指定されています：{items}。画面での変更は次回の起動時に反映されます。",
  "settings.diagnostics.pathsNoOverrides": "起動引数による上書きはありません。",
  "settings.update.checking": "更新を確認中…",
  "settings.update.upToDate": "最新バージョンです",
  "settings.update.available": "新しいバージョンがあります：v{version}",
  "settings.update.failed":
    "取得に失敗しました。しばらくしてから再試行してください",
  "settings.update.refresh": "更新",
  "settings.update.download": "ダウンロードへ",
  "settings.update.refreshFailed": "更新の確認に失敗しました：{message}",

  "toast.saved": "設定を保存しました",
  "toast.saveFailed": "保存に失敗しました：{message}",
  "toast.loginSuccess": "ログインしました",
  "toast.loginFailed": "ログインが完了しませんでした：{message}",
  "toast.loginPending": "開いたブラウザーでログインを完了してください…",
  "toast.companionOpened":
    "配信コンパニオンを開きました。接続後に新しいメッセージの受信を開始します",
  "toast.companionOpening": "配信コンパニオンを開いています…",
  "toast.sourceRestarted": "配信プラットフォームに再接続しています",
  "toast.actionFailed": "操作に失敗しました：{message}",
  "toast.undo": "元に戻す",
  "toast.undone": "元に戻しました",
  "toast.undoFailed": "元に戻せませんでした：{message}",
  "toast.undoneLocal": "元に戻しました。保存後に反映されます",

  "overlay.disabled": "Web コメントはオフです",
  "overlay.disabledHint": "コンソールの「表示と連携」でオンにしてください。",
  "overlay.disconnected": "接続が切れました。再接続しています…",
  "overlay.connecting": "コメントに接続しています…",
  "overlay.empty": "最初のメッセージを待っています…",
  "overlay.presentTitle": "在席",
  "overlay.metric.online": "オンライン",
  "overlay.metric.watching": "視聴",
  "overlay.metric.heat": "人気度",
  "overlay.highlightTitle": "強調メッセージ",
  "overlay.highlightEmpty": "強調メッセージを待っています…",
  "overlay.streamAria": "コメントストリーム",
  "overlay.currency.amount": "¥{amount}",
  "overlay.morePresent": "+{count}",

  "transfer.button": "インポート/エクスポート",
  "transfer.title": "インポート/エクスポート",
  "transfer.description":
    "現在のリスト：{scope}。ファイルには書き出した場所が記録され、同じ場所のファイルだけをインポートできます。",
  "transfer.exportTitle": "エクスポート",
  "transfer.exportDescription": "現在のリストの全項目を書き出します。",
  "transfer.exportButton": "JSON を書き出す",
  "transfer.exporting": "書き出し中…",
  "transfer.exportSuccess": "書き出しました",
  "transfer.exportFailed": "書き出せませんでした",
  "transfer.importTitle": "インポート",
  "transfer.importDescription":
    "同じ場所から書き出した JSON ファイルを選択するか、ここにドロップするとインポートできます。",
  "transfer.dropHere": "JSON ファイルをここにドロップ",
  "transfer.dropHint": "またはクリックしてファイルを選択",
  "transfer.dropOverlay": "離して JSON ファイルをインポート",
  "transfer.fileTooLarge": "ファイルが 16 MB を超えています。",
  "transfer.invalidFile":
    "このファイルを読み取れません。このアプリで書き出した JSON ファイルを選択してください。",
  "transfer.formatUnsupported":
    "このエクスポート形式のバージョンには対応していません。",
  "transfer.scopeMismatch":
    "このファイルは「{fileScope}」から書き出されたため、「{expectedScope}」にはインポートできません。",
  "transfer.structureInvalid":
    "ファイルの構造が正しくありません。対応する場所の書き出しファイルを選択してください。",
  "transfer.exportedAt": "書き出し日時：{time}",
  "transfer.versionInfo": "書き出し元 {version} · {channel}",
  "transfer.versionMismatch":
    "ファイルは {fileVersion}（{fileChannel}）で書き出されましたが、現在のアプリは {currentVersion}（{currentChannel}）です。バージョンまたは更新チャネルが異なるため、インポート前に互換性を確認してください。",
  "transfer.itemsStyles": "メッセージスタイル",
  "transfer.itemsRules": "ルール",
  "transfer.noItems": "ファイルにインポートできる項目がありません。",
  "transfer.unsavedWarning":
    "インポートは現在の設定に追加されます。未保存の変更も保持され、保存後に反映されます。",
  "transfer.mappingHint":
    "同じ ID のスタイルは名前・色・メッセージテンプレートを更新します。それ以外は追加され、既存のスタイルは削除されません。",
  "transfer.ruleHint":
    "インポートしたルールは新しいルール ID でリストの末尾に追加されます。既存のルールは変更されず、保存後に反映されます。",
  "transfer.confirmTitle": "インポートの確認",
  "transfer.confirmDescriptionStyles":
    "内容を確認してください。インポートするとすぐにこのコンピューターへ保存され、既存の項目は削除されません。",
  "transfer.confirmDescriptionRules":
    "内容を確認してください。インポートはまず現在のページに反映され、保存後に有効になります。既存のルールは削除されません。",
  "transfer.confirmButton": "インポートする",
  "transfer.back": "戻る",
  "transfer.importing": "インポート中…",
  "transfer.importedStyles":
    "{count} 件のメッセージスタイルをインポートしました",
  "transfer.importedRules":
    "{count} 件のルールをインポートしました。保存後に反映されます",
  "transfer.importFailed": "インポートできませんでした：{message}",
  "transfer.scope.styles": "メッセージスタイル",
  "transfer.scope.highlight": "強調ルール",
  "transfer.scope.osc": "VRChat インタラクションルール",
  "transfer.scope.vts": "VTS 連携ルール",
  "transfer.scope.dglab": "コヨーテ操作ルール",
  "transfer.scope.webhook": "Webhook ルール",

  "validation.numberNotNegative": "{field}は負の値にできません",
  "validation.name": "名前を入力してください",
  "validation.nameLong": "名前は 100 文字以内で入力してください",
  "validation.template": "メッセージテンプレートを入力してください",
  "validation.templateLong":
    "メッセージテンプレートは 500 文字以内で入力してください",
  "validation.mappingColor": "色は #RRGGBB 形式で指定してください",
  "validation.amount":
    "金額は負の値にできません。最高金額は最低金額以上にしてください",
  "validation.param": "パラメーター名を入力してください",
  "validation.amountFlow": "最高金額は最低金額以上にしてください",
  "validation.paramName":
    "英数字、アンダースコア、ピリオド、非 ASCII 文字が使えます（対応が不完全な場合があります）。",
} satisfies Record<MessageKey, string>;
