package demo.ordinary

import kotlin.math.max

data class User(val id: Int, val name: String)

interface Repository {
  fun find(id: Int): User?
  fun save(user: User)
}

class MemoryRepository : Repository {
  private val users = mutableMapOf<Int, User>()

  override fun find(id: Int): User? = users[id]

  override fun save(user: User) {
    users[user.id] = user
  }
}

object Registry {
  fun create(): Repository = MemoryRepository()
}

enum class Level { LOW, HIGH }

typealias UserMap = Map<Int, User>

fun topLevel(a: Int, b: Int): Int = max(a, b)

val defaultUser: User = User(1, "ann")
var counter = 0
