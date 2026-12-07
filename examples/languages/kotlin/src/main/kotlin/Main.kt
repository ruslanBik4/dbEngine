// Uses the code generated into shop/db by: generate_db -driver sqlite -lang kotlin
import org.jetbrains.exposed.v1.core.eq
import org.jetbrains.exposed.v1.core.greater
import org.jetbrains.exposed.v1.jdbc.Database
import org.jetbrains.exposed.v1.jdbc.transactions.transaction
import shop.db.*
import java.time.LocalDateTime

fun main(args: Array<String>) {
    val file = args.firstOrNull() ?: "../shop.db"
    Database.connect("jdbc:sqlite:$file", driver = "org.sqlite.JDBC")

    transaction {
        // Upsert on the unique email: running the example again updates Ann.
        CustomersRepository.upsert(Customers(name = "Ann", email = "ann@example.com", vip = true, createdAt = LocalDateTime.now()))
        val ann = CustomersRepository.select(CustomersTable.email eq "ann@example.com").single()

        val id = OrdersRepository.insert(Orders(customerId = ann.id, total = 145.0, note = "gift wrap"))
        println("Kotlin: new order $id for customer ${ann.id}")

        val order = OrdersRepository.find(id) ?: error("order not found")
        OrdersRepository.update(order.copy(shippedAt = LocalDateTime.now()))

        val big = OrdersRepository.select(OrdersTable.total greater 100.0).sortedByDescending { it.id }
        println("Kotlin: ${big.size} orders over 100, last shipped: ${big.first().shippedAt != null}")
    }
}
