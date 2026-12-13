import { computed, h, reactive, ref } from 'vue'
import {
  AddConcept,
  AddGroup,
  AddStockConcept,
  AddStockGroup,
  Follow,
  GetAllGroupStocks,
  GetAllStockConcepts,
  GetConceptList,
  GetFollowList,
  GetGroupList,
  InitializeGroupSort,
  RemoveGroup,
  RemoveStockConcept,
  RemoveStockGroup,
  UpdateGroup
} from '../../../wailsjs/go/main/App'
import { EventsEmit } from '../../../wailsjs/runtime'

// 分组/概念管理：分组 CRUD 与排序初始化、股票-分组/股票-概念归属映射刷新、
// 关注并加入分组、新建/重命名/删除分组、新建概念、设置分组/设置概念下拉
export function useGroupManager({
  // 共享状态（由 stock.vue 持有）
  groupList, conceptList, codeToGroupNames, codeToGroupIds, codeToConceptNames, codeToConceptIds,
  currentGroupId, stocks, followList, tableGroupFilter, showPopover, pendingAddStockConcept,
  data, message, dialog, route,
  // 依赖方法（stock.vue 提供）
  monitor, loadFollowStocks,
}) {
  // 添加一个获取分组列表的函数，用于处理初始化逻辑
  function fetchGroupList() {
    InitializeGroupSort().then(initResult => {
      if (initResult) {
        GetGroupList().then(result => {
          groupList.value = result
          if (route.query.groupId) {
            message.success("切换分组:" + route.query.groupName)
            currentGroupId.value = Number(route.query.groupId)
          }
        })
      } else {
        message.error("初始化分组序号失败")
      }
    })
  }

  // 刷新「股票代码 -> 所属分组名/ID 数组」映射，供「全部」标签页表格的分组列与分组筛选使用。
  // 一次拉取全量 group_stock_info（含 GroupInfo），前端按 stockCode 聚合。
  function refreshCodeToGroups() {
    GetAllGroupStocks().then(list => {
      const nameMap = new Map()
      const idMap = new Map()
      if (Array.isArray(list)) {
        for (const gs of list) {
          const code = gs.stockCode
          if (!code) continue
          const gname = gs.groupInfo && gs.groupInfo.name ? gs.groupInfo.name : ''
          const gid = gs.groupInfo && gs.groupInfo.ID ? gs.groupInfo.ID : 0
          if (gname && gid) {
            if (!nameMap.has(code)) nameMap.set(code, [])
            nameMap.get(code).push({ id: gid, name: gname })
          }
          if (gid) {
            if (!idMap.has(code)) idMap.set(code, [])
            idMap.get(code).push(gid)
          }
        }
      }
      codeToGroupNames.value = nameMap
      codeToGroupIds.value = idMap
    }).catch(err => { console.error("GetAllGroupStocks error:", err) })
  }

  // 刷新「股票代码 -> 所属概念名/ID 数组」映射，供「全部」标签页表格概念列与概念筛选使用。
  // 一次拉取全量 stock_concept_relation（含 ConceptInfo），前端按 stockCode 聚合。
  function refreshCodeToConcepts() {
    GetAllStockConcepts().then(list => {
      const nameMap = new Map()
      const idMap = new Map()
      if (Array.isArray(list)) {
        for (const cs of list) {
          const code = cs.stockCode
          if (!code) continue
          const cname = cs.conceptInfo && cs.conceptInfo.name ? cs.conceptInfo.name : ''
          const cid = cs.conceptInfo && cs.conceptInfo.ID ? cs.conceptInfo.ID : 0
          if (cname && cid) {
            if (!nameMap.has(code)) nameMap.set(code, [])
            nameMap.get(code).push({ id: cid, name: cname })
          }
          if (cid) {
            if (!idMap.has(code)) idMap.set(code, [])
            idMap.get(code).push(cid)
          }
        }
      }
      codeToConceptNames.value = nameMap
      codeToConceptIds.value = idMap
    }).catch(err => { console.error("GetAllStockConcepts error:", err) })
  }

  // 关注时的分组选择下拉选项（参考形态选股 allStockList.vue）
  const followGroupOptions = computed(() => {
    const opts = [{label: '默认（不分组）', key: 0}]
    groupList.value.forEach(g => opts.push({label: g.name, key: g.ID}))
    opts.push({type: 'divider', key: 'divider'})
    opts.push({label: '新建分组', key: 'new'})
    return opts
  })

  // 「设置分组」下拉选项：分组列表 + 分隔符 + 新建分组（与关注下拉一致，复用 new 流程）
  const setGroupOptions = computed(() => {
    const opts = []
    groupList.value.forEach(g => opts.push({label: g.name, key: g.ID}))
    opts.push({type: 'divider', key: 'divider'})
    opts.push({label: '新建分组', key: 'new'})
    return opts
  })

  // 「设置概念」下拉选项：概念列表 + 分隔符 + 新建概念（概念不产生页签）
  const setConceptOptions = computed(() => {
    const opts = []
    conceptList.value.forEach(c => opts.push({label: c.name, key: c.ID}))
    opts.push({type: 'divider', key: 'divider'})
    opts.push({label: '新建概念', key: 'new'})
    return opts
  })

  // 新建分组后待关注的股票（null 表示非关注流程打开的分组弹窗）
  const pendingFollow = ref(null)
  // 「设置分组」时新建分组后待加入的股票（null 表示非设置分组流程打开的分组弹窗）
  const pendingAddStockGroup = ref(null)

  function groupNameById(id) {
    const g = groupList.value.find(item => item.ID === id)
    return g ? g.name : ''
  }

  function handleFollowSelect(key) {
    if (key === 'new') {
      if (!data?.code) {
        message.error("请输入有效股票代码")
        showPopover.value = true
        return
      }
      pendingFollow.value = {code: data.code, name: data.name}
      addTabModel.value = {name: '', sort: 1}
      addTabPane.value = true
      return
    }
    doFollowStock(Number(key))
  }

  // 关注并加入分组（groupId=0 表示不分组），参考形态选股 doFollow
  function doFollowStock(groupId) {
    if (!data?.code) {
      message.error("请输入有效股票代码")
      showPopover.value = true
      return
    }
    if (stocks.value.includes(data.code)) {
      message.error("已经关注了")
      return
    }
    Follow(data.code).then(result => {
      if (result === "关注成功") {
        // 后端 Follow 把 us 前缀归一化为 gb_，前端 stocks 数组需同步
        if (data.code.startsWith("us")) {
          data.code = "gb_" + data.code.replace("us", "").toLowerCase()
        }
        stocks.value.push(data.code)
        message.success(groupId > 0 ? `已关注，并加入分组「${groupNameById(groupId)}」` : '关注成功')
        // 加入分组（code 用 gb_ 格式，与后端 followed_stock.stock_code 一致）
        if (groupId > 0) {
          AddStockGroup(groupId, data.code).then(() => {
            GetGroupList().then(gList => { groupList.value = gList })
            // 刷新「全部」标签页表格的分组列映射
            refreshCodeToGroups()
            if (currentGroupId.value === groupId) {
              updateTab(currentGroupId.value)
            }
          }).catch(err => message.error('加入分组失败: ' + (err?.message || err)))
        }
        GetFollowList(currentGroupId.value).then(result => { followList.value = result })
        monitor()
      } else {
        message.error(result)
      }
    }).catch(err => message.error('关注失败: ' + (err?.message || err)))
  }

  const addTabModel = ref({
    name: '',
    sort: 1,
  })
  const addTabPane = ref(false)

  function addTab() {
    addTabPane.value = true
  }

  function saveTabPane() {
    AddGroup(addTabModel.value).then(result => {
      message.info(result)
      addTabPane.value = false
      GetGroupList().then(gList => {
        groupList.value = gList
        // 通知 App.vue 菜单栏立即刷新分组子项
        EventsEmit("groupListChanged")
        // 若来自关注流程的新建分组，创建成功后执行关注+加分组
        if (pendingFollow.value) {
          const created = gList.find(g => g.name === addTabModel.value.name)
          const pf = pendingFollow.value
          pendingFollow.value = null
          if (created) {
            data.code = pf.code
            data.name = pf.name
            doFollowStock(created.ID)
          }
        }
        // 若来自「设置分组」流程的新建分组，创建成功后把股票加入新分组
        if (pendingAddStockGroup.value) {
          const created = gList.find(g => g.name === addTabModel.value.name)
          const ps = pendingAddStockGroup.value
          pendingAddStockGroup.value = null
          if (created) {
            AddStockGroupInfo(created.ID, ps.code, ps.name)
          }
        }
      })
    })
  }

  // 概念标签：新建概念弹窗状态与保存逻辑（名称忽略大小写去重，复用已存在概念）
  const addConceptModel = ref({
    name: '',
    sort: 1,
  })
  const addConceptPane = ref(false)

  function saveConceptPane() {
    const rawName = (addConceptModel.value.name || '').trim()
    if (!rawName) {
      message.warning('请输入概念名称')
      return
    }
    // AddConcept 后端做大小写无关去重（幂等），成功后刷新列表
    AddConcept({ name: rawName, sort: addConceptModel.value.sort }).then(result => {
      message.info(result)
      addConceptPane.value = false
      GetConceptList().then(cList => {
        conceptList.value = cList
        // 若来自「设置概念」流程，把股票加入新建（或已存在同名）概念
        if (pendingAddStockConcept.value) {
          const ps = pendingAddStockConcept.value
          pendingAddStockConcept.value = null
          // 大小写无关查找，复用已存在概念（去重的关键）
          const created = cList.find(c => (c.name || '').toLowerCase() === rawName.toLowerCase())
          if (created) {
            AddStockConceptInfo(created.ID, ps.code, ps.name)
          }
        }
      })
    }).catch(err => message.error('添加概念失败: ' + (err?.message || err)))
  }

  // 修改分组名称
  const renameTabPane = ref(false)
  const renameModel = reactive({id: 0, name: ''})

  function openRenameGroup() {
    const g = groupList.value.find(item => item.ID === currentGroupId.value)
    if (!g) {
      message.warning('请先选择一个分组')
      return
    }
    renameModel.id = g.ID
    renameModel.name = g.name
    renameTabPane.value = true
  }

  function saveRenameGroup() {
    const newName = renameModel.name.trim()
    if (!newName) {
      message.warning('请输入分组名称')
      return
    }
    UpdateGroup(renameModel.id, newName).then(result => {
      message.info(result)
      renameTabPane.value = false
      GetGroupList().then(gList => {
        groupList.value = gList
        // 通知 App.vue 菜单栏立即刷新分组子项
        EventsEmit("groupListChanged")
      })
    }).catch(err => message.error('修改失败: ' + (err?.message || err)))
  }

  function AddStockGroupInfo(groupId, code, name) {
    // 注意：不要把 gb_ 前缀转成 us。后端 Follow 已把美股存为 gb_aapl（us→gb_ + ToLower），
    // AddStockGroup 原样写入 group_stock_info.stock_code，GetFollowList(groupId) 再用该字段
    // IN 匹配 followed_stock.stock_code。若转成 usaapl 会导致美股分组关联失败（卡片上看不到）。
    AddStockGroup(groupId, code).then(result => {
      message.info(result)
      GetGroupList().then(gList => {
        groupList.value = gList
      })
      // 刷新「全部」标签页表格的分组列映射
      refreshCodeToGroups()
      // 当前正处于目标分组时，刷新该分组，让新成员立即可见
      if (currentGroupId.value === groupId) {
        updateTab(currentGroupId.value)
      }
    }).catch(err => {
      message.error('设置分组失败: ' + (err?.message || err))
    })
  }

  // 「设置分组」下拉的统一选中处理：new → 打开新建分组弹窗（创建后把股票加入）；普通项 → 切换（未所属加入 / 已所属移出）
  function handleSetGroupSelect(groupId, stockCode, stockName) {
    if (groupId === 'new') {
      pendingAddStockGroup.value = {code: stockCode, name: stockName}
      addTabModel.value = {name: '', sort: 1}
      addTabPane.value = true
      return
    }
    const belongSet = new Set(codeToGroupIds.value.get(stockCode) || [])
    if (belongSet.has(groupId)) {
      // 已所属该分组 → 移出（不切换页签，仅刷新映射）
      RemoveStockGroup(stockCode, stockName, groupId).then(result => {
        message.info(result)
        refreshCodeToGroups()
      })
    } else {
      AddStockGroupInfo(groupId, stockCode, stockName)
    }
  }

  // 「设置分组」下拉的统一 option 渲染：new 项蓝色加 ➕；普通项右侧显示绿色 ✓（若已所属）
  function renderSetGroupLabel(option, stockCode) {
    if (option.key === 'new') {
      return h('div', {style: 'color:#2080f0; font-weight:bold;'}, '➕ 新建分组')
    }
    const belongSet = new Set(codeToGroupIds.value.get(stockCode) || [])
    return h('div', {style: 'display:flex; justify-content:space-between; align-items:center; min-width:120px;'}, [
      h('span', null, option.label),
      belongSet.has(option.key) ? h('span', {style: 'color:#18a058; margin-left:8px; font-weight:bold;'}, '✓') : null
    ])
  }

  // 把股票加入概念（概念不产生页签，仅刷新映射）
  function AddStockConceptInfo(conceptId, code, name) {
    AddStockConcept(conceptId, code).then(result => {
      message.info(result)
      GetConceptList().then(cList => { conceptList.value = cList })
      // 刷新「全部」标签页表格的概念列映射
      refreshCodeToConcepts()
    }).catch(err => {
      message.error('设置概念失败: ' + (err?.message || err))
    })
  }

  // 「设置概念」下拉的统一选中处理：new → 打开新建概念弹窗（创建后把股票加入）；普通项 → 切换（未所属加入 / 已所属移出）
  function handleSetConceptSelect(conceptId, stockCode, stockName) {
    if (conceptId === 'new') {
      pendingAddStockConcept.value = {code: stockCode, name: stockName}
      addConceptModel.value = {name: '', sort: 1}
      addConceptPane.value = true
      return
    }
    const belongSet = new Set(codeToConceptIds.value.get(stockCode) || [])
    if (belongSet.has(conceptId)) {
      // 已所属该概念 → 移出
      RemoveStockConcept(stockCode, stockName, conceptId).then(result => {
        message.info(result)
        refreshCodeToConcepts()
      })
    } else {
      AddStockConceptInfo(conceptId, stockCode, stockName)
    }
  }

  // 「设置概念」下拉的统一 option 渲染：new 项蓝色加 ➕；普通项右侧显示绿色 ✓（若已所属）
  function renderSetConceptLabel(option, stockCode) {
    if (option.key === 'new') {
      return h('div', {style: 'color:#2080f0; font-weight:bold;'}, '➕ 新建概念')
    }
    const belongSet = new Set(codeToConceptIds.value.get(stockCode) || [])
    return h('div', {style: 'display:flex; justify-content:space-between; align-items:center; min-width:120px;'}, [
      h('span', null, option.label),
      belongSet.has(option.key) ? h('span', {style: 'color:#18a058; margin-left:8px; font-weight:bold;'}, '✓') : null
    ])
  }

  function updateTab(name) {
    const tabId= Number(name)
    currentGroupId.value = tabId;
    loadFollowStocks(tabId, true)
  }

  function delTab(groupId) {
    let infos = groupList.value = groupList.value.filter(item => item.ID === Number(groupId))
    dialog.create({
      title: '删除分组',
      type: 'warning',
      content: '确定要删除[' + infos[0].name + ']分组吗？分组数据将不能恢复哟！',
      positiveText: '确定',
      negativeText: '取消',
      onPositiveClick: () => {
        RemoveGroup(Number(groupId)).then(result => {
          message.info(result)
          // 若「全部」标签页正在按被删分组筛选，重置为「全部分组」
          if (tableGroupFilter.value === Number(groupId)) tableGroupFilter.value = 0
          GetGroupList().then(result => {
            groupList.value = result
            // 通知 App.vue 菜单栏立即刷新分组子项
            EventsEmit("groupListChanged")
          })
          // 分组删除后成员关系变化，刷新「全部」标签页表格的分组列映射
          refreshCodeToGroups()
        })
      }
    })
  }

  function delStockGroup(code, name, groupId) {
    RemoveStockGroup(code, name, groupId).then(result => {
      updateTab(groupId)
      // 刷新「全部」标签页表格的分组列映射
      refreshCodeToGroups()
      message.info(result)
    })
  }

  return {
    // 状态
    pendingFollow,
    pendingAddStockGroup,
    addTabModel,
    addTabPane,
    addConceptModel,
    addConceptPane,
    renameTabPane,
    renameModel,
    followGroupOptions,
    setGroupOptions,
    setConceptOptions,
    // 方法
    fetchGroupList,
    refreshCodeToGroups,
    refreshCodeToConcepts,
    groupNameById,
    handleFollowSelect,
    doFollowStock,
    addTab,
    saveTabPane,
    saveConceptPane,
    openRenameGroup,
    saveRenameGroup,
    AddStockGroupInfo,
    handleSetGroupSelect,
    renderSetGroupLabel,
    AddStockConceptInfo,
    handleSetConceptSelect,
    renderSetConceptLabel,
    updateTab,
    delTab,
    delStockGroup,
  }
}
