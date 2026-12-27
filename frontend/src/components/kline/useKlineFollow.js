import { computed, ref } from 'vue'
import { Follow, UnFollow, GetFollowList, GetGroupList, AddStockGroup, AddGroup } from '../../../wailsjs/go/main/StockService'
import { EventsEmit } from '../../../wailsjs/runtime'
import { fromEastMoneyCode } from './codeConvert'

export function useKlineFollow({ getCode, message }) {
  const isFollowed = ref(false)
  const followLoading = ref(false)
  const followGroupList = ref([])
  const addGroupShow = ref(false)
  const addGroupName = ref('')
  const pendingFollowCode = ref(null)

  const followGroupOptions = computed(() => {
    const opts = [{ label: '默认（不分组）', key: 0 }]
    followGroupList.value.forEach(g => opts.push({ label: g.name, key: g.ID }))
    opts.push({ type: 'divider', key: 'divider' })
    opts.push({ label: '新建分组', key: 'new' })
    return opts
  })

  async function refreshFollowStatus() {
    const code = getCode()
    if (!code) {
      isFollowed.value = false
      return
    }
    const internalCode = fromEastMoneyCode(code)
    try {
      const [list, groups] = await Promise.all([GetFollowList(0), GetGroupList()])
      followGroupList.value = groups || []
      const followed = (list || []).some(item => {
        if (item.StockCode === internalCode) return true
        if (internalCode.startsWith('us') && item.StockCode === 'gb_' + internalCode.slice(2).toLowerCase()) return true
        return false
      })
      isFollowed.value = followed
    } catch {
      isFollowed.value = false
    }
  }

  function handleFollowSelect(key) {
    if (key === 'new') {
      const code = getCode()
      if (!code) {
        message.error('请输入有效股票代码')
        return
      }
      pendingFollowCode.value = fromEastMoneyCode(code)
      addGroupName.value = ''
      addGroupShow.value = true
      return
    }
    doFollowStock(Number(key))
  }

  function saveAddGroup() {
    const name = addGroupName.value.trim()
    if (!name) {
      message.warning('请输入分组名称')
      return
    }
    AddGroup({ name, sort: 1 }).then(result => {
      message.info(result)
      addGroupShow.value = false
      GetGroupList().then(gList => {
        followGroupList.value = gList || []
        EventsEmit('groupListChanged')
        if (pendingFollowCode.value) {
          const created = (gList || []).find(g => g.name === name)
          pendingFollowCode.value = null
          if (created) {
            doFollowStock(created.ID)
          }
        }
      })
    }).catch(err => message.error('新建分组失败: ' + (err?.message || err)))
  }

  function doFollowStock(groupId) {
    const code = getCode()
    if (!code) {
      message.error('请输入有效股票代码')
      return
    }
    if (followLoading.value) return
    followLoading.value = true
    const internalCode = fromEastMoneyCode(code)
    Follow(internalCode).then(result => {
      if (result === '关注成功') {
        isFollowed.value = true
        const groupName = followGroupList.value.find(g => g.ID === groupId)?.name || ''
        message.success(groupId > 0 ? `已关注，并加入分组「${groupName}」` : '关注成功')
        if (groupId > 0) {
          let groupCode = internalCode
          if (internalCode.startsWith('us')) {
            groupCode = 'gb_' + internalCode.slice(2).toLowerCase()
          }
          AddStockGroup(groupId, groupCode).then(() => {
            GetGroupList().then(gList => { followGroupList.value = gList || [] })
          }).catch(err => message.error('加入分组失败: ' + (err?.message || err)))
        }
      } else {
        message.error(result)
      }
    }).catch(err => message.error('关注失败: ' + (err?.message || err))).finally(() => {
      followLoading.value = false
    })
  }

  function unfollowStock() {
    const code = getCode()
    if (!code || followLoading.value) return
    followLoading.value = true
    const internalCode = fromEastMoneyCode(code)
    UnFollow(internalCode).then(result => {
      message.success(result)
      isFollowed.value = false
    }).catch(err => message.error('取消关注失败: ' + (err?.message || err))).finally(() => {
      followLoading.value = false
    })
  }

  return {
    isFollowed,
    followLoading,
    followGroupOptions,
    addGroupShow,
    addGroupName,
    refreshFollowStatus,
    handleFollowSelect,
    saveAddGroup,
    unfollowStock,
  }
}
